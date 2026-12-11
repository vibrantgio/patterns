package shell_test

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/patterns/shell"
	"github.com/vibrantgio/theme/tokens"
)

// goroutine returns the id of the calling goroutine.
func goroutine() int64 {
	buf := make([]byte, 64)
	buf = buf[:runtime.Stack(buf, false)]
	buf = bytes.TrimPrefix(buf, []byte("goroutine "))
	id, _ := strconv.ParseInt(string(buf[:bytes.IndexByte(buf, ' ')]), 10, 64)
	return id
}

// loopRig runs a memory in an mvu loop, as an application does. The test
// goroutine stands in for the window: it sends the frames' messages to win
// and closes win when the window closes.
type loopRig struct {
	m        *shell.ArrangementMemory
	win      chan mvu.Message
	sent     *shell.SentArrangement
	runner   rx.Subscription
	models   rx.Subscription
	updating atomic.Int64
	outside  atomic.Int64
	updates  atomic.Int64
	writes   chan shell.Arrangement
}

func newLoopRig(t *testing.T, m *shell.ArrangementMemory) *loopRig {
	t.Helper()
	r := &loopRig{m: m, win: make(chan mvu.Message, 1), writes: make(chan shell.Arrangement, 16)}
	shell.WrapArrangementWrite(m, func(a shell.Arrangement, write func(shell.Arrangement) error) error {
		if r.updating.Load() != goroutine() {
			r.outside.Add(1)
		}
		err := write(a)
		r.writes <- a
		return err
	})
	r.sent = shell.NewSentArrangement(func(_ layout.Context, msg mvu.Message) { r.win <- msg })
	update := func(n int, msg mvu.Message) (int, mvu.Command) {
		r.updating.Store(goroutine())
		defer r.updating.Store(0)
		switch msg := msg.(type) {
		case shell.ArrangementMessage:
			r.updates.Add(1)
			return n + 1, m.Update(msg)
		}
		return n, mvu.DoNothing()
	}
	init := func() (int, mvu.Command) { return 0, mvu.DoNothing() }
	models, runner := mvu.Loop(m.Messages(rx.Recv(r.win)), init, update)
	r.runner = runner
	r.models = models.Go()
	t.Cleanup(func() {
		r.models.Unsubscribe()
		r.runner.Unsubscribe()
		r.runner.Wait()
		if n := r.outside.Load(); n != 0 {
			t.Errorf("%d writes of the file ran outside the update call; want each one inside it", n)
		}
	})
	return r
}

// frame lays out a two-column window whose arrangement is a, as the
// window's goroutine does.
func (r *loopRig) frame(a shell.Arrangement) {
	gtx := measureCtx(twoColSize)
	f := shell.TwoColumn{
		PaneWidth:      a.PaneWidth,
		InspectorWidth: a.InspectorWidth,
		PaneHidden:     !a.PaneShown,
		Main:           fillNothing,
		Sent:           r.sent,
	}
	f.Layout(gtx, tokens.PlatformLight)
}

// close closes the window in the order of mvu's Render: the layers leave
// the models first, then the window's messages end. It returns after the
// update wrote the file.
func (r *loopRig) close(t *testing.T) {
	t.Helper()
	r.models.Unsubscribe()
	close(r.win)
	start := time.Now()
	if !r.m.Wait() {
		t.Error("Wait returned false; want the update to take the close")
	}
	if waited := time.Since(start); waited > time.Second {
		t.Errorf("Wait returned after %v; want it to return when the update takes the close", waited)
	}
}

// keep lays out each arrangement in one window of the rig, then closes the
// window.
func keep(t *testing.T, m *shell.ArrangementMemory, as ...shell.Arrangement) {
	t.Helper()
	r := newLoopRig(t, m)
	for _, a := range as {
		r.frame(a)
	}
	r.close(t)
}

// TestArrangementIsWrittenByTheUpdate runs the memory in an mvu loop. The
// file is written once after a drag stands still for the delay, and once
// at the close for a change inside the delay. Each write runs inside the
// update call, on the goroutine that runs it.
func TestArrangementIsWrittenByTheUpdate(t *testing.T) {
	def := shell.Arrangement{PaneWidth: 240, InspectorWidth: 320, PaneShown: true}
	limits := shell.Limits{Pane: shell.Clamp{Min: 160, Max: 480}, Inspector: shell.Clamp{Min: 160, Max: 640}}
	path := filepath.Join(t.TempDir(), "layout.json")
	const delay = 100 * time.Millisecond
	m := shell.OpenArrangement(path, delay, def, limits)
	r := newLoopRig(t, m)

	r.frame(def)
	r.frame(def)
	var last shell.Arrangement
	frames := 0
	for w := unit.Dp(250); w <= 300; w += 10 {
		last = shell.Arrangement{PaneWidth: w, InspectorWidth: 320, PaneShown: true}
		r.frame(last)
		frames++
	}
	stood := time.Now()
	select {
	case got := <-r.writes:
		if since := time.Since(stood); since < delay-10*time.Millisecond {
			t.Errorf("the file was written %v after the drag stopped; want it after the delay, %v", since, delay)
		}
		if got != last {
			t.Errorf("the update wrote %+v; want the arrangement at the end of the drag, %+v", got, last)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the update wrote no file after the delay")
	}
	select {
	case got := <-r.writes:
		t.Errorf("one drag gave a second write, %+v; want one write", got)
	case <-time.After(2 * delay):
	}
	if delays := r.updates.Load() - int64(frames); delays > 2 {
		t.Errorf("one drag of %d frames gave %d messages of the delay; want at most 2, one delay at a time", frames, delays)
	}

	closed := shell.Arrangement{PaneWidth: 300, InspectorWidth: 320, PaneShown: false}
	r.frame(closed)
	r.close(t)
	select {
	case got := <-r.writes:
		if got != closed {
			t.Errorf("the update wrote %+v at the close; want %+v", got, closed)
		}
	default:
		t.Fatal("the update wrote no file at the close for a change inside the delay")
	}
	if got := shell.OpenArrangement(path, delay, def, limits).Arrangement(); got != closed {
		t.Errorf("the next launch opens on %+v; want the arrangement at the close, %+v", got, closed)
	}
	select {
	case got := <-r.writes:
		t.Errorf("the delay of the last change wrote %+v after the close; want no write", got)
	case <-time.After(2 * delay):
	}
}

// TestNilArrangementMemoryKeepsNothing reads the nil memory that a stored
// render and a failed RememberArrangement use.
func TestNilArrangementMemoryKeepsNothing(t *testing.T) {
	var m *shell.ArrangementMemory
	if got := m.Arrangement(); got != (shell.Arrangement{}) {
		t.Errorf("a nil memory opens on %+v; want the zero arrangement", got)
	}
	if !m.Wait() {
		t.Error("a nil memory's Wait returned false")
	}
	if cmd := m.Update(shell.ArrangementMessage{}); cmd.Observable == nil {
		t.Error("a nil memory's Update gave no command; want DoNothing")
	}

	gtx := measureCtx(image.Pt(400, 300))
	f := shell.TwoColumn{PaneWidth: 240, Main: fillNothing}
	f.Layout(gtx, tokens.PlatformLight)
	f.PaneWidth = 300
	f.Layout(gtx, tokens.PlatformLight)
}

// TestArrangementFileStatesOnlyItsColumns writes a two-column window's
// file: it has no key for a list or an inspector.
func TestArrangementFileStatesOnlyItsColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layout.json")
	m := shell.OpenArrangement(path, time.Hour,
		shell.Arrangement{PaneWidth: 240, PaneShown: true}, shell.Limits{Pane: shell.Clamp{Min: 160, Max: 480}})
	keep(t, m, shell.Arrangement{PaneWidth: 240, PaneShown: true}, shell.Arrangement{PaneWidth: 300, PaneShown: true})
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"list", "inspector"} {
		if containsKey(string(data), key) {
			t.Errorf("a two-column window's file has the key %q:\n%s", key, data)
		}
	}
}
