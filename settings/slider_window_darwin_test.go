//go:build darwin

package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/f32"
	gioinput "gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/components/textsize"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
)

// sliderChildEnv routes this binary, run again, to a slider scenario. Its
// value names the scenario. sliderKeptEnv names the file that the
// scenario's State keeps its text size in.
const (
	sliderChildEnv = "VGIO_SETTINGS_SLIDER_CHILD"
	sliderKeptEnv  = "VGIO_SETTINGS_SLIDER_KEPT"

	sliderDrag   = "drag"
	sliderClicks = "clicks"
	sliderArrows = "arrows"
	sliderMenu   = "menu"
)

// The slider's low end, a step near its middle and its high end in the
// Settings window, in dp. The group's content is 328 dp wide under a 20 dp
// margin and a 16 dp padding, so the 240 dp slider runs from x 124 to x
// 364. The 40 dp row starts at y 36.
const (
	sliderLowX  = 142
	sliderMidX  = 242
	sliderHighX = 342
	sliderRowY  = 56
)

// How long the child waits for one input's frame or one change.
const sliderAction = 5 * time.Second

// sliderInput is one input that a frame of the Settings window queues on
// the test's router: a pointer event at x, in dp, or a key press.
type sliderInput struct {
	kind pointer.Kind
	x    int32
	key  key.Name
}

func clickAt(x int32) []sliderInput {
	return []sliderInput{{kind: pointer.Press, x: x}, {kind: pointer.Release, x: x}}
}

var leftArrow = sliderInput{key: key.NameLeftArrow}

// sliderChild opens a real main window and, through the application's
// update, the real Settings window with the text size's group. The loop
// merges the Settings window's messages and has the two cases that an
// application writes. The update takes a slider's Message only while it
// has taken fewer than the scenario allows, so the scenario holds the
// Messages and lets them go one by one.
//
// The child queues Gio pointer and key events on the slider, in a frame of
// the real Settings window, through an input.Router of the test's own. The
// press gives the slider the router's focus. The knob's place shows in the
// text size of the next Message that the slider sends, so each scenario
// ends with the text sizes that the update took.
func sliderChild(scenario string) int {
	fail := func(format string, args ...any) int {
		fmt.Printf(format+"\n", args...)
		return windowChildFailed
	}
	size := textsize.New()
	if path := os.Getenv(sliderKeptEnv); path != "" {
		size.KeepIn(path)
	}
	th := rx.Of(theme.Default())
	prefs := New(th, Group{Content: size.SettingsContent})
	items := size.MenuItems()

	// latest holds the text size of the stream's latest Value. The stream
	// skips a Value that a later one replaces, so the update takes the
	// slider's Messages one at a time, and each check reads the Value after
	// one Message.
	var latest atomic.Int32
	latestSub := size.Values().Subscribe(rx.GoroutineContext(), func(v textsize.Value, _ error, done bool) {
		if !done {
			latest.Store(int32(v.TextSize()))
		}
	})
	defer latestSub.Unsubscribe()

	var allowed, taken, waiting atomic.Int32
	update := func(n int, msg mvu.Message) (int, mvu.Command) {
		switch m := msg.(type) {
		case textsize.Message:
			if !slices.ContainsFunc(items, func(it desktop.MenuItem) bool { return it.Msg == msg }) {
				waiting.Add(1)
				for taken.Load() >= allowed.Load() {
					time.Sleep(5 * time.Millisecond)
				}
				waiting.Add(-1)
				taken.Add(1)
			}
			size.Update(m)
		case Message:
			prefs.Update(m)
		}
		return n, mvu.DoNothing()
	}

	main := mvu.NewWindow(app.Title("settings slider test: main"), app.Size(unit.Dp(360), unit.Dp(200)))
	var mainSize atomic.Int32
	mainLayer := rx.Map(size.Values(), func(v textsize.Value) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			textsize.Frame(gtx)
			mainSize.Store(int32(v.TextSize()))
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	})
	go main.Render(mainLayer).Wait()

	// The router is used only on the Settings window's goroutine. inputs
	// gives the next frame the events that it queues.
	router := new(gioinput.Router)
	inputs := make(chan []sliderInput, 1)
	inputFrames := make(chan struct{}, 8)
	var frames atomic.Int32
	var window atomic.Pointer[mvu.Window]
	prefs.render = func(w *mvu.Window, layer rx.Observable[layout.Widget]) error {
		window.Store(w)
		probe := rx.Map(layer, func(inner layout.Widget) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				var in []sliderInput
				select {
				case in = <-inputs:
				default:
				}
				for _, i := range in {
					if i.key != "" {
						router.Queue(key.Event{Name: i.key, State: key.Press})
						continue
					}
					e := pointer.Event{
						Kind:     i.kind,
						Source:   pointer.Mouse,
						Position: f32.Pt(float32(gtx.Dp(unit.Dp(i.x))), float32(gtx.Dp(sliderRowY))),
					}
					if i.kind != pointer.Release {
						e.Buttons = pointer.ButtonPrimary
					}
					router.Queue(e)
				}
				sgtx := gtx
				sgtx.Source = router.Source()
				d := inner(sgtx)
				router.Frame(gtx.Ops)
				frames.Add(1)
				if in != nil {
					inputFrames <- struct{}{}
				}
				return d
			}
		})
		return w.Render(probe).Wait()
	}

	menu := make(chan mvu.Message, 2)
	models, runner := mvu.Loop(rx.Merge(main.Messages(), rx.Recv(menu), prefs.Messages()),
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

	menu <- prefs.Item().Msg
	if !await(windowFirstFrame, func() bool { return frames.Load() > 0 }) {
		fmt.Println("the Settings window drew no frame")
		return windowChildNoWindow
	}
	time.Sleep(time.Second)

	// act gives the input to a frame of its own, as an input that AppKit
	// delivers gives the window a frame.
	act := func(in ...sliderInput) bool {
		inputs <- in
		window.Load().Window().Invalidate()
		select {
		case <-inputFrames:
			return true
		case <-time.After(sliderAction):
			return false
		}
	}
	// settle waits until the Settings window draws a frame that the test
	// did not ask for: the frame of the stream's new Value. A later input
	// then meets that Value.
	settle := func(before int32) {
		await(sliderAction, func() bool { return frames.Load() > before })
		time.Sleep(300 * time.Millisecond)
	}
	// step lets the update take one more of the slider's Messages, and
	// waits until the stream gives want.
	step := func(want tokens.TextSize) int {
		n := allowed.Add(1)
		if !await(sliderAction, func() bool { return taken.Load() == n && tokens.TextSize(latest.Load()) == want }) {
			return fail("after the update took %d of the slider's Messages the text size is %d, want %d",
				taken.Load(), latest.Load(), want)
		}
		return windowChildPassed
	}
	// steps checks the text size after each further Message of the
	// slider, and then that the update took total Messages in all.
	steps := func(total int, want ...tokens.TextSize) int {
		for _, w := range want {
			if r := step(w); r != windowChildPassed {
				return r
			}
		}
		allowed.Add(100)
		time.Sleep(500 * time.Millisecond)
		if got := taken.Load(); int(got) != total {
			return fail("the update took %d of the slider's Messages, want %d", got, total)
		}
		return windowChildPassed
	}
	last := tokens.TextSizeSteps - 1
	at := tokens.TextSizeAt
	// The slider's step at sliderMidX is the platform's text size.
	mid := at(3)

	switch scenario {
	case sliderDrag:
		// A drag from the low end to the high end, and then a left arrow,
		// while the update holds every Message.
		for _, in := range []sliderInput{
			{kind: pointer.Press, x: sliderLowX},
			{kind: pointer.Move, x: sliderMidX},
			{kind: pointer.Move, x: sliderHighX},
			{kind: pointer.Release, x: sliderHighX},
			leftArrow,
		} {
			if !act(in) {
				return fail("the Settings window drew no frame for %v while the update holds", in)
			}
		}
		return steps(4, at(0), mid, at(last), at(last-1))

	case sliderClicks:
		// Five clicks while the update holds. The update takes each
		// Message, in order, and the main window draws the last.
		for _, x := range []int32{sliderLowX, sliderMidX, sliderLowX, sliderMidX, sliderHighX} {
			if !act(clickAt(x)...) {
				return fail("the Settings window drew no frame for the click at %d while the update holds", x)
			}
		}
		before := frames.Load()
		if r := steps(5, at(0), mid, at(0), mid, at(last)); r != windowChildPassed {
			return r
		}
		if !await(sliderAction, func() bool { return tokens.TextSize(mainSize.Load()) == at(last) }) {
			return fail("the main window drew text size %d, want %d", mainSize.Load(), at(last))
		}
		if !await(sliderAction, func() bool { return frames.Load() > before }) {
			return fail("the Settings window drew no frame by itself after the update took the clicks")
		}
		return windowChildPassed

	case sliderArrows:
		// The State keeps the largest text size, so the new slider's knob
		// starts at the high end. A click on the knob gives the slider the
		// focus and sends no Message. Two left arrows while the update holds
		// give two steps. After the update takes the first, a third arrow
		// steps from the second.
		if !act(clickAt(sliderHighX)...) || !act(leftArrow) || !act(leftArrow) {
			return fail("the Settings window drew no frame for an input while the update holds")
		}
		before := frames.Load()
		if r := step(at(last - 1)); r != windowChildPassed {
			return r
		}
		settle(before)
		if !act(leftArrow) {
			return fail("the Settings window drew no frame for the third arrow")
		}
		return steps(3, at(last-2), at(last-3))

	case sliderMenu:
		// A click at the high end, and the menu's Actual Size after it,
		// while the update holds. The text size ends at the menu item's.
		// After that a right arrow steps from the text size, not from the
		// click.
		if !act(clickAt(sliderHighX)...) {
			return fail("the Settings window drew no frame for the click")
		}
		if !await(sliderAction, func() bool { return waiting.Load() == 1 }) {
			return fail("the click's Message did not reach the update")
		}
		menu <- items[textsize.ActualSize].Msg
		before := frames.Load()
		if r := step(mid); r != windowChildPassed {
			return r
		}
		settle(before)
		if !act(sliderInput{key: key.NameRightArrow}) {
			return fail("the Settings window drew no frame for the right arrow")
		}
		return steps(2, at(4))
	}
	return fail("no slider scenario %q", scenario)
}

// runSliderChild runs the slider scenario in a child process, with a kept
// text size when kept is not nil, and fails t unless the child passes.
func runSliderChild(t *testing.T, scenario string, kept *tokens.TextSize) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), sliderChildEnv+"="+scenario)
	if kept != nil {
		path := filepath.Join(t.TempDir(), "textsize.json")
		data, err := json.Marshal(map[string]tokens.TextSize{"textSize": *kept})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		cmd.Env = append(cmd.Env, sliderKeptEnv+"="+path)
	}
	out, err := cmd.CombinedOutput()
	t.Logf("child: %s", out)
	if err == nil {
		return
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("running the child failed: %v", err)
	}
	if exit.ExitCode() == windowChildNoWindow {
		t.Fatalf("no window drew; when-idle holds the display awake, so this is a fault")
	}
	t.Fatalf("the child exited %d, want %d", exit.ExitCode(), windowChildPassed)
}

// During a drag the slider's Messages follow the pointer while the update
// holds them, and a left arrow after the drag steps from the high end, not
// from the text size. The update takes each Message once, in order.
//
// The test does not cover AppKit's delivery of native pointer and key
// events, or the focus that a native click gives: the events and the focus
// go through the test's own router. A stand-in channel gives the menu
// items' Messages in place of the menu bar.
func TestTheSettingsSliderKeepsItsPlaceDuringADrag(t *testing.T) {
	runSliderChild(t, sliderDrag, nil)
}

// Five clicks while the update holds reach the update as five Messages, in
// order, and the main window draws the last click's text size.
func TestEverySliderMessageReachesTheUpdate(t *testing.T) {
	runSliderChild(t, sliderClicks, nil)
}

// Two left arrows before the update give two steps, and a third arrow
// after the update took only the first steps from the second.
func TestTwoArrowKeysBeforeTheUpdateGiveTwoSteps(t *testing.T) {
	largest := tokens.TextSizeLargest
	runSliderChild(t, sliderArrows, &largest)
}

// A menu item's Message after the slider's sets the text size last, and
// the next step of the slider goes from the menu item's text size.
func TestAMenuItemAfterTheSliderSetsTheTextSizeLast(t *testing.T) {
	runSliderChild(t, sliderMenu, nil)
}
