//go:build darwin

package settings

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/patterns/settings/internal/windowsource"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

// placeChildEnv routes this binary, run again, to an application with a
// Settings window. Its value is the place that the window must appear at:
// placeCentre, or an x and a y. placeThenEnv names what the child does next.
const (
	placeChildEnv = "VGIO_SETTINGS_PLACE_CHILD"
	placeThenEnv  = "VGIO_SETTINGS_PLACE_THEN"
	placeNameEnv  = "VGIO_SETTINGS_PLACE_NAME"

	placeCentre = "centre"
	placeReopen = "close and open again"
	placeQuit   = "quit"

	placeMain  = "settings place test: main"
	placeMoved = "moved to "

	// ANSI key codes.
	keyComma = 43
	keyQ     = 12
)

// The middle of an odd number of points falls between two points.
const placeTolerance = 1

type sighting struct {
	windowsource.Frame
	first, last time.Time
}

// A sightings holds each frame that the window server had for each window of
// the process, in order, from before the window opens.
type sightings struct {
	mu   sync.Mutex
	seen map[int][]sighting
}

func (s *sightings) watch() {
	for {
		now := time.Now()
		windows := windowsource.OnScreen()
		s.mu.Lock()
		for _, w := range windows {
			frames := s.seen[w.Number]
			if n := len(frames); n > 0 && frames[n-1].Frame == w.Frame {
				frames[n-1].last = now
			} else {
				s.seen[w.Number] = append(frames, sighting{Frame: w.Frame, first: now, last: now})
			}
		}
		s.mu.Unlock()
		time.Sleep(time.Millisecond)
	}
}

func (s *sightings) of(number int) []sighting {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]sighting(nil), s.seen[number]...)
}

func placeChild(want string) int {
	fail := func(format string, args ...any) int {
		fmt.Printf(format+"\n", args...)
		return windowChildFailed
	}
	await := func(d time.Duration, ok func() bool) bool {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if ok() {
				return true
			}
		}
		return ok()
	}

	main := mvu.NewWindow(app.Title(placeMain), app.Size(unit.Dp(360), unit.Dp(200)))
	const row = 70
	// The content comes late, so the window has time to be seen too early.
	late := func(rx.Observable[theme.Theme]) rx.Observable[layout.Widget] {
		return rx.Defer(func() rx.Observable[layout.Widget] {
			content := make(chan layout.Widget, 1)
			time.AfterFunc(300*time.Millisecond, func() { content <- rowOf(row) })
			return rx.Recv(content)
		})
	}
	s := New(rx.Of(theme.Default()), Group{Content: late}, Group{Content: late})
	if name := os.Getenv(placeNameEnv); name != "" {
		if err := s.Keep(name); err != nil {
			return fail("Keep: %v", err)
		}
	}
	menu := desktop.NewMenuBar(main, s.Item())
	update := func(n int, msg mvu.Message) (int, mvu.Command) {
		if m, ok := msg.(Message); ok {
			s.Update(m)
		}
		return n, mvu.DoNothing()
	}
	models, runner := mvu.Loop(rx.Merge(main.Messages(), menu.Messages(), s.Messages()),
		func() (int, mvu.Command) { return 0, mvu.DoNothing() }, update)
	defer runner.Unsubscribe()
	drawn := make(chan struct{})
	var once sync.Once
	main.OnConfigure(func() { once.Do(func() { close(drawn) }) })
	go func() {
		err := main.Render(rx.Map(models, func(int) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
		})).Wait()
		if err != nil {
			os.Exit(windowChildFailed)
		}
		os.Exit(windowChildPassed)
	}()
	select {
	case <-drawn:
	case <-time.After(windowFirstFrame):
		fmt.Println("the main window drew no frame")
		return windowChildNoWindow
	}
	time.Sleep(time.Second)

	watched := &sightings{seen: map[int][]sighting{}}
	go watched.watch()

	height := int(2*tokens.Spacing.S5 + tokens.Spacing.S5 + 2*(2*tokens.Spacing.S4+row))
	// open gives the place that the window appeared at.
	open := func(want string, before int) (windowsource.Frame, int, error) {
		if !windowsource.Press(",", keyComma) {
			return windowsource.Frame{}, 0, errors.New("no window took Cmd-comma")
		}
		number := 0
		if !await(windowFirstFrame, func() bool {
			number = windowsource.Number(Title)
			return number != 0 && number != before && len(watched.of(number)) > 0
		}) {
			return windowsource.Frame{}, 0, errors.New("Cmd-comma showed no Settings window")
		}
		time.Sleep(1200 * time.Millisecond)
		frames := watched.of(number)
		if len(frames) != 1 || frames[0].last.Sub(frames[0].first) < time.Second {
			return windowsource.Frame{}, 0, fmt.Errorf("the user saw the window with the frames %+v, want one frame for a second", frames)
		}
		got := frames[0].Frame
		if got.Width != Width || got.Height <= height || got.Height > height+60 {
			return got, 0, fmt.Errorf("the window is %d × %d, want %d and a content of %d with a title bar", got.Width, got.Height, Width, height)
		}
		if !windowsource.Fixed(Title) {
			return got, 0, errors.New("the user can resize the window")
		}
		var x, y int
		if want == placeCentre {
			room := windowsource.Room(placeMain)
			x, y = room.X+(room.Width-got.Width)/2, room.Y+(room.Height-got.Height)/2
		} else if _, err := fmt.Sscanf(want, "%d %d", &x, &y); err != nil {
			return got, 0, err
		}
		if abs(got.X-x) > placeTolerance || abs(got.Y-y) > placeTolerance {
			return got, 0, fmt.Errorf("the window appeared at %d, %d, want %d, %d (%s)", got.X, got.Y, x, y, want)
		}
		return got, number, nil
	}

	got, number, err := open(want, 0)
	if err != nil {
		return fail("%v", err)
	}
	fmt.Printf("the window appeared at %+v\n", got)
	then := os.Getenv(placeThenEnv)
	if then == "" {
		return windowChildPassed
	}

	moved := fmt.Sprintf("%d %d", got.X+140, got.Y-90)
	windowsource.Move(Title, got.X+140, got.Y-90)
	fmt.Println(placeMoved + moved)
	// The close and the quit come inside the write's delay.
	if then == placeQuit {
		if !windowsource.Press("q", keyQ) {
			return fail("no window took Cmd-Q")
		}
		time.Sleep(windowStep)
		return fail("the application did not end at Cmd-Q")
	}
	windowsource.Close(Title)
	if !await(windowStep, func() bool { return s.one.Window() == nil }) {
		return fail("the window closed and its run did not end")
	}
	if got, _, err = open(moved, number); err != nil {
		return fail("after the close: %v", err)
	}
	fmt.Printf("the window appeared again at %+v\n", got)
	return windowChildPassed
}

func abs(v int) int { return max(v, -v) }

// runPlaceChild gives the place that the child moved the window to.
func runPlaceChild(t *testing.T, home, name, want, then string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "HOME="+home, placeChildEnv+"="+want, placeThenEnv+"="+then, placeNameEnv+"="+name)
	out, err := cmd.CombinedOutput()
	t.Logf("child: %s", out)
	if err != nil {
		t.Fatalf("the child failed: %v", err)
	}
	for line := range strings.Lines(string(out)) {
		if at, ok := strings.CutPrefix(line, placeMoved); ok {
			return strings.TrimSpace(at)
		}
	}
	return ""
}

const placeName = "settings place test"

func placeFile(home string) string {
	return filepath.Join(home, "Library", "Application Support", placeName, "window-settings.json")
}

func writePlace(t *testing.T, home, content string) {
	t.Helper()
	path := placeFile(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTheWindowAppearsAtTheCentreAndAgainWhereTheUserLeftIt(t *testing.T) {
	home := t.TempDir()
	runPlaceChild(t, home, placeName, placeCentre, placeReopen)
	if _, err := os.Stat(placeFile(home)); err != nil {
		t.Fatalf("the place is not in the test's directory: %v", err)
	}
}

func TestTheWindowKeepsItsPlaceOverCmdQ(t *testing.T) {
	home := t.TempDir()
	moved := runPlaceChild(t, home, placeName, placeCentre, placeQuit)
	if moved == "" {
		t.Fatal("the child did not move the window")
	}
	runPlaceChild(t, home, placeName, moved, "")
}

func TestAPlaceOnNoScreenGivesTheCentre(t *testing.T) {
	home := t.TempDir()
	writePlace(t, home, `{"x":90000,"y":90000}`)
	runPlaceChild(t, home, placeName, placeCentre, "")
}

func TestAKeptSizeIsNotApplied(t *testing.T) {
	home := t.TempDir()
	writePlace(t, home, `{"x":200,"y":160,"width":900,"height":700}`)
	runPlaceChild(t, home, placeName, "200 160", "")
}

func TestWithNoNameTheWindowAppearsAtTheCentreAndKeepsNothing(t *testing.T) {
	home := t.TempDir()
	runPlaceChild(t, home, "", placeCentre, placeQuit)
	runPlaceChild(t, home, "", placeCentre, "")
	left, err := filepath.Glob(filepath.Join(home, "Library", "Application Support", "*", "*"))
	if err != nil || len(left) != 0 {
		t.Fatalf("the application kept %v (%v), want nothing", left, err)
	}
}
