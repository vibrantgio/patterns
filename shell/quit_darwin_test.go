//go:build darwin

package shell_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/theme/tokens"
)

// The value is the path of the child's file. A window needs app.Main on the
// process's main goroutine, and app.Main never returns, so the child is this
// binary run again.
const quitChildEnv = "VGIO_SHELL_QUIT_CHILD"

const (
	quitChildChanged = "changed"
	// No test run lasts this long, so only the close message can write the
	// file.
	quitChildDelay = time.Hour
	// A first frame needs a cold process and a GPU surface.
	quitChildLimit = time.Minute
)

const (
	quitPaneBefore unit.Dp = 240
	quitPaneAfter  unit.Dp = 300
)

type quitChildWiden struct{}

func TestMain(m *testing.M) {
	path := os.Getenv(quitChildEnv)
	if path == "" {
		os.Exit(m.Run())
	}
	go quitChild(path)
	app.Main()
}

// The child ends as the applications end: os.Exit follows Render.
func quitChild(path string) {
	w := mvu.NewWindow(shell.PaneWindow(
		app.Title("shell quit test"), app.Size(unit.Dp(800), unit.Dp(400)))...)
	widths := shell.OpenArrangement(path, quitChildDelay,
		shell.Arrangement{PaneWidth: quitPaneBefore, PaneShown: true},
		shell.Limits{Pane: shell.Clamp{Min: 160, Max: 480}})

	// Its stream never ends, as in the applications, and the quit must not wait
	// for it.
	bar := desktop.NewMenuBar(w, desktop.MenuItem{Menu: "Test", Title: "Item", Msg: quitChildWiden{}})

	update := func(pane unit.Dp, msg mvu.Message) (unit.Dp, mvu.Command) {
		switch msg := msg.(type) {
		case quitChildWiden:
			return quitPaneAfter, mvu.DoNothing()
		case shell.ArrangementMessage:
			cmd := widths.Update(msg)
			if !shell.IsWindowClosed(msg) {
				fmt.Println(quitChildChanged)
			}
			return pane, cmd
		}
		return pane, mvu.DoNothing()
	}
	models, runner := mvu.Loop(rx.Merge(widths.Messages(w.Messages()), bar.Messages()),
		func() (unit.Dp, mvu.Command) { return widths.Arrangement().PaneWidth, mvu.DoNothing() }, update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()

	layer := rx.Defer(func() rx.Observable[layout.Widget] {
		sent := new(shell.SentArrangement)
		widened := false
		return rx.Map(models, func(pane unit.Dp) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Max
				shell.TwoColumn{PaneWidth: pane, Main: fillNothing, Sent: sent}.Layout(gtx, tokens.PlatformLight)
				// The first layout sends no width, so the change comes after it.
				if !widened {
					widened = true
					mvu.MessageOp{Message: quitChildWiden{}}.Add(gtx.Ops)
				}
				return layout.Dimensions{Size: size}
			}
		})
	})
	if err := w.Render(layer).Wait(); err != nil {
		fmt.Println("the run ended with an error:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

// NSRunningApplication's terminate sends the quit Apple event, as the Dock's
// Quit does. It runs in osascript because Go does not support cgo in test files.
func sendQuit(ctx context.Context, pid int) error {
	script := fmt.Sprintf(`ObjC.import("AppKit"); $.NSRunningApplication.runningApplicationWithProcessIdentifier(%d).terminate`, pid)
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	if got := strings.TrimSpace(string(out)); got != "true" {
		return fmt.Errorf("terminate answered %q", got)
	}
	return nil
}

func TestAQuitInsideTheDelayKeepsTheChangedWidth(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), quitChildLimit)
	defer cancel()
	path := filepath.Join(t.TempDir(), "layout.json")

	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), quitChildEnv+"="+path)
	var errs strings.Builder
	cmd.Stderr = &errs
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewReader(out)
	first, _ := lines.ReadString('\n')
	changed := strings.TrimSpace(first) == quitChildChanged
	_, before := os.Stat(path)
	var sent error
	if changed {
		sent = sendQuit(ctx, cmd.Process.Pid)
	}
	if !changed || sent != nil {
		cancel()
	}
	rest, _ := io.ReadAll(lines)
	err = cmd.Wait()
	t.Logf("the child ended: %v\n%s%s%s", err, first, rest, errs.String())
	if !changed {
		t.Fatal("the child's update got no changed width; when-idle holds the display awake, so this is a fault")
	}
	if !errors.Is(before, fs.ErrNotExist) {
		t.Fatalf("the file existed before the quit (%v), so the test shows nothing", before)
	}
	if sent != nil {
		t.Fatalf("the platform did not send the quit: %v", sent)
	}
	if err != nil {
		t.Fatalf("the child ended with %v, want a clean end", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no file after the process ended: %v", err)
	}
	var kept shell.Arrangement
	if err := json.Unmarshal(data, &kept); err != nil {
		t.Fatal(err)
	}
	if want := (shell.Arrangement{PaneWidth: quitPaneAfter, PaneShown: true}); kept != want {
		t.Fatalf("the file holds %+v after the process ended, want %+v", kept, want)
	}
}
