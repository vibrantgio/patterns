//go:build darwin

package settings

import (
	"context"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

// windowChildEnv routes this binary, run again, to the real-window
// scenario. A window needs app.Main on the process's main goroutine, and
// app.Main never returns.
const windowChildEnv = "VGIO_SETTINGS_WINDOW_CHILD"

// What the child's exit statuses mean to the parent. A Go panic exits 2.
const (
	windowChildPassed   = 0
	windowChildFailed   = 1
	windowChildNoWindow = 3
)

// How long the child waits for each step. A first frame needs a cold
// process and a GPU surface.
const (
	windowFirstFrame = 20 * time.Second
	windowStep       = 10 * time.Second
)

// perGroup is the number of messages that each of the two test groups
// sends, one in each frame.
const perGroup = 60

// sent is the message that the control in a test group sends: the group's
// index and the message's place in the group's series.
type sent struct{ group, n int }

func TestMain(m *testing.M) {
	if scenario := os.Getenv(sliderChildEnv); scenario != "" {
		go func() { os.Exit(sliderChild(scenario)) }()
		app.Main()
	}
	if os.Getenv(windowChildEnv) == "" {
		os.Exit(m.Run())
	}
	go func() { os.Exit(windowChild()) }()
	app.Main()
}

// sender is the content of a test group: a control that sends one message
// in each frame until it has sent perGroup, and asks for the next frame
// while it sends. Its height in dp is the latest value of heights. After
// its last message it closes done.
func sender(index int, heights rx.Observable[unit.Dp], done chan struct{}) rx.Observable[layout.Widget] {
	return rx.Defer(func() rx.Observable[layout.Widget] {
		n := 0
		return rx.Map(heights, func(h unit.Dp) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				if n < perGroup {
					mvu.MessageOp{Message: sent{group: index, n: n}}.Add(gtx.Ops)
					n++
					if n == perGroup {
						close(done)
					}
					gtx.Execute(op.InvalidateCmd{})
				}
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(h))}
			}
		})
	})
}

// windowChild opens a main window and, through the application's update,
// the Settings window with two test groups. It reports through its exit
// status.
//
// The update holds the first of the groups' messages until both groups
// have sent all of theirs, and then takes 1 ms for each. A window that
// waits for the update draws no frame after its first few messages, so
// its groups never finish. After the hold, the update must get every
// message once, in the order of the frames: group 0 before group 1 in
// each frame.
//
// The window must be as tall as its groups: 40 dp and 60 dp of content.
// When the second group's content grows to 100 dp, the window must grow
// by 40 dp. A second use of the item must open no second window, and the
// raise that it asks for must give the open window a frame.
func windowChild() int {
	fail := func(format string, args ...any) int {
		fmt.Printf(format+"\n", args...)
		return windowChildFailed
	}

	main := mvu.NewWindow(app.Title("settings test: main"), app.Size(unit.Dp(360), unit.Dp(200)))
	go main.Render().Wait()

	done0, done1 := make(chan struct{}), make(chan struct{})
	heights1 := make(chan unit.Dp, 1)
	heights1 <- 60
	s := New(rx.Of(theme.Default()),
		Group{Content: fixed(sender(0, rx.Of[unit.Dp](40), done0))},
		Group{Content: fixed(sender(1, rx.Recv(heights1), done1))},
	)

	// The probe runs on the Settings window's goroutine. It reports the
	// frame's size in dp.
	var opens, frames atomic.Int32
	var height, width atomic.Int32
	s.render = func(w *mvu.Window, layer rx.Observable[layout.Widget]) error {
		opens.Add(1)
		probe := rx.Map(layer, func(inner layout.Widget) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				d := inner(gtx)
				width.Store(int32(math.Round(float64(gtx.Constraints.Max.X) / float64(gtx.Metric.PxPerDp))))
				height.Store(int32(math.Round(float64(gtx.Constraints.Max.Y) / float64(gtx.Metric.PxPerDp))))
				frames.Add(1)
				return d
			}
		})
		return w.Render(probe).Wait()
	}

	got := make(chan sent, 4*perGroup)
	allSent := make(chan struct{})
	go func() { <-done0; <-done1; close(allSent) }()
	update := func(n int, msg mvu.Message) (int, mvu.Command) {
		switch m := msg.(type) {
		case Message:
			s.Update(m)
		case sent:
			<-allSent
			time.Sleep(time.Millisecond)
			got <- m
		}
		return n, mvu.DoNothing()
	}
	// menu stands for the menu bar: the item's message goes through it.
	menu := make(chan mvu.Message, 2)
	models, runner := mvu.Loop(rx.Merge(main.Messages(), rx.Recv(menu), s.Messages()),
		func() (int, mvu.Command) { return 0, mvu.DoNothing() }, update)
	defer runner.Unsubscribe()
	modelsSub := models.Go()
	defer modelsSub.Unsubscribe()

	await := func(d time.Duration, ok func() bool) bool {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if ok() {
				return true
			}
		}
		return ok()
	}

	menu <- s.Item().Msg
	if !await(windowFirstFrame, func() bool { return frames.Load() > 0 }) {
		fmt.Println("the Settings window drew no frame")
		return windowChildNoWindow
	}

	select {
	case <-allSent:
	case <-time.After(windowStep):
		return fail("the window stopped drawing while the update held its messages")
	}
	for i := range 2 * perGroup {
		want := sent{group: i % 2, n: i / 2}
		select {
		case m := <-got:
			if m != want {
				return fail("message %d is %+v, want %+v", i, m, want)
			}
		case <-time.After(windowStep):
			return fail("the update got %d of %d messages", i, 2*perGroup)
		}
	}
	select {
	case m := <-got:
		return fail("the update got a message after the series: %+v", m)
	case <-time.After(200 * time.Millisecond):
	}

	margin, pad := int32(tokens.Spacing.S5), int32(tokens.Spacing.S4)
	want := margin + (2*pad + 40) + margin + (2*pad + 60) + margin
	if !await(windowStep, func() bool { return height.Load() == want && width.Load() == Width }) {
		return fail("the window's content is %d × %d dp, want %d × %d", width.Load(), height.Load(), Width, want)
	}
	heights1 <- 100
	if !await(windowStep, func() bool { return height.Load() == want+40 }) {
		return fail("after the group grew by 40 dp the window is %d dp tall, want %d", height.Load(), want+40)
	}

	// A second use goes through the update to OneWindow.Show, which mvu's
	// own real-window test shows to bring the open window to the front.
	main.Raise()
	before := frames.Load()
	menu <- s.Item().Msg
	if !await(windowStep, func() bool { return frames.Load() > before }) {
		return fail("a second use of the item gave the open window no frame")
	}
	time.Sleep(200 * time.Millisecond)
	if n := opens.Load(); n != 1 {
		return fail("the item opened %d windows, want 1", n)
	}
	fmt.Println("the Settings window gave every message in order, followed its groups, and a second use opened no second window")
	return windowChildPassed
}

// The real Settings window gives the update every message of its groups'
// controls, in order, while the update holds them; it is as tall as its
// groups; and a second use of the item opens no second window.
func TestARealSettingsWindowGivesEveryMessageFollowsItsGroupsAndOpensOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), windowChildEnv+"=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Logf("child: %s", out)
		return
	}
	code := -1
	if exit, ok := err.(*exec.ExitError); ok {
		code = exit.ExitCode()
	}
	switch code {
	case windowChildNoWindow:
		t.Fatalf("no window drew; when-idle holds the display awake, so this is a fault:\n%s", out)
	default:
		t.Fatalf("the child failed (%v):\n%s", err, out)
	}
}
