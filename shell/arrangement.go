package shell

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
)

// The arrangement has a file of its own beside the file the window's frame is
// kept in, so each is damaged or missing on its own without costing the other.
const arrangementFile = "layout.json"

// It equals the delay the window's own frame is kept on: dragging a boundary
// and dragging the window's edge are the same gesture at the same speed, so the
// two files settle together rather than one trailing the other.
const arrangementDelay = 500 * time.Millisecond

// The shown state is kept because a reader who sends the pane away and finds
// it back on the next launch is reading a defect.
//
// Widths are device-independent, which makes a kept width the same physical
// measure on a screen of a different pixel density.
//
// A width of zero is a column the window does not have, and it writes no key:
// a two-column window's file says nothing about a list.
type Arrangement struct {
	PaneWidth      unit.Dp `json:"pane"`
	ListWidth      unit.Dp `json:"list,omitempty"`
	InspectorWidth unit.Dp `json:"inspector,omitempty"`
	PaneShown      bool    `json:"paneShown"`
}

// Below the minimum a column is narrower than what stands in it; above the
// maximum it is no longer a column beside the document but a second one
// competing with it.
type Clamp struct{ Min, Max unit.Dp }

// A zero maximum states no ceiling rather than no clamp: the platform gives the
// list column a minimum with nothing over it, and a clamp that went inert on a
// missing ceiling would drop the minimum with it. A clamp stating neither
// leaves w where it is.
func (c Clamp) clamp(w unit.Dp) unit.Dp {
	if w < c.Min {
		return c.Min
	}
	if c.Max > 0 && w > c.Max {
		return c.Max
	}
	return w
}

// What comes out of the file is a number a text editor can put there, and a
// window the reader cannot use is not worth obeying a file for, so every width
// arriving from outside passes through the limits.
type Limits struct{ Pane, List, Inspector Clamp }

func (l Limits) clamped(a Arrangement) Arrangement {
	a.PaneWidth = l.Pane.clamp(a.PaneWidth)
	a.ListWidth = l.List.clamp(a.ListWidth)
	a.InspectorWidth = l.Inspector.clamp(a.InspectorWidth)
	return a
}

// A NaN answers false to every comparison a clamp makes and would come out of
// one untouched, so it is caught before the clamp rather than inside it.
func (a Arrangement) plausible() bool {
	for _, v := range []unit.Dp{a.PaneWidth, a.ListWidth, a.InspectorWidth} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return false
		}
	}
	return true
}

// Each method takes a nil receiver and then keeps nothing. A stored render lays
// out a window that no person uses, and it must not write over the file of a
// real window.
type ArrangementMemory struct {
	saved Arrangement

	path  string
	delay time.Duration
	// It is a field so that a test can see each write and the goroutine that makes
	// it.
	write func(Arrangement) error

	// Only Update reads and writes these fields, so they need no lock.
	current   Arrangement
	unwritten bool
	// One delay at a time runs, because each message of a delay makes the loop give
	// a new model and the window draw again.
	armed        bool
	changedSince bool
	ended        bool
	done         chan struct{}
}

// def is the arrangement of a window with no kept file. The application calls
// it before its loop starts.
//
// An error means that the OS cannot name its config directory. The nil memory
// that comes with the error opens the window on def and keeps nothing.
func RememberArrangement(appName string, def Arrangement, limits Limits) (*ArrangementMemory, error) {
	if appName == "" {
		return nil, errors.New("shell: remembering an arrangement needs an application name")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return OpenArrangement(filepath.Join(dir, appName, arrangementFile), arrangementDelay, def, limits), nil
}

func OpenArrangement(path string, delay time.Duration, def Arrangement, limits Limits) *ArrangementMemory {
	saved := limits.clamped(def)
	if kept, ok := loadArrangement(path); ok {
		saved = limits.clamped(kept)
	}
	m := &ArrangementMemory{saved: saved, path: path, delay: delay, done: make(chan struct{})}
	m.write = func(a Arrangement) error { return saveArrangement(m.path, a) }
	return m
}

// The arrangement does not change after [OpenArrangement], so any goroutine can
// read it.
func (m *ArrangementMemory) Arrangement() Arrangement {
	if m == nil {
		return Arrangement{}
	}
	return m.saved
}

// The application's update gives each one to [ArrangementMemory.Update].
type ArrangementMessage struct {
	kind arrangementKind
	a    Arrangement
}

type arrangementKind int

const (
	_ arrangementKind = iota
	arrangementChanged
	arrangementSettled
	windowClosed
)

// When the delay ends after a newer change, Update starts the delay again, so
// one drag of a splitter gives one write. When the window closes, Update writes
// an arrangement that it has not written yet, because the person expects to
// find the last change at the next launch. A failed write is dropped: the next
// change writes the file again.
//
// The application calls Update from its update function and returns the
// command.
func (m *ArrangementMemory) Update(msg ArrangementMessage) mvu.Command {
	if m == nil {
		return mvu.DoNothing()
	}
	switch msg.kind {
	case arrangementChanged:
		m.current, m.unwritten = msg.a, true
		if m.armed {
			m.changedSince = true
			break
		}
		return m.arm()
	case arrangementSettled:
		m.armed = false
		if m.changedSince {
			return m.arm()
		}
		m.flush()
	case windowClosed:
		m.flush()
		if !m.ended {
			m.ended = true
			close(m.done)
		}
	}
	return mvu.DoNothing()
}

func (m *ArrangementMemory) arm() mvu.Command {
	m.armed, m.changedSince = true, false
	// rx.Timer, not time.Sleep: the runner can stop a timer at the end of
	// the loop.
	return mvu.Command{Observable: rx.Map(rx.Timer[int](m.delay), func(int) mvu.Message {
		return ArrangementMessage{kind: arrangementSettled}
	})}
}

func (m *ArrangementMemory) flush() {
	if !m.unwritten {
		return
	}
	m.unwritten = false
	_ = m.write(m.current)
}

// The application merges the result into its loop in place of window, and its
// update gives the message added after the window's last one to
// [ArrangementMemory.Update]. A window's
// stream completes when the window closes.
func (m *ArrangementMemory) Messages(window rx.Observable[mvu.Message]) rx.Observable[mvu.Message] {
	if m == nil {
		return window
	}
	return window.EndWith(ArrangementMessage{kind: windowClosed})
}

// It bounds [ArrangementMemory.Wait]: an application whose update does not give
// the message to Update must still end.
const closeWait = 2 * time.Second

// False means that Update did not handle the close message within closeWait:
// the application does not merge Messages or has no case for
// [ArrangementMessage]. The application calls Wait after the window's Render
// ends and before it exits, because the process ends with the main goroutine
// and the update must write the file first.
func (m *ArrangementMemory) Wait() bool {
	if m == nil {
		return true
	}
	select {
	case <-m.done:
		return true
	case <-time.After(closeWait):
		return false
	}
}

// It is a frame value: the window's goroutine reads and writes it during
// layout. Each window holds its own, in the state that its layer makes once.
// The first frame sends nothing, because the window opened with that
// arrangement.
type SentArrangement struct {
	a    Arrangement
	have bool
	// It is a field so that a test can collect the messages without a window.
	post func(layout.Context, mvu.Message)
}

// A frame sends no message when nothing changed, because each message makes the
// loop give a new model and the window draw again.
func (s *SentArrangement) send(gtx layout.Context, a Arrangement) {
	if s == nil {
		return
	}
	if !s.have {
		s.a, s.have = a, true
		return
	}
	if a == s.a {
		return
	}
	s.a = a
	msg := ArrangementMessage{kind: arrangementChanged, a: a}
	if s.post != nil {
		s.post(gtx, msg)
		return
	}
	mvu.MessageOp{Message: msg}.Add(gtx.Ops)
}

// No file, an unreadable one, damaged JSON and a width that is not a number all
// answer the same false, because they all mean the same thing to the caller:
// open on the defaults.
func loadArrangement(path string) (Arrangement, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Arrangement{}, false
	}
	var a Arrangement
	if err := json.Unmarshal(data, &a); err != nil {
		return Arrangement{}, false
	}
	if !a.plausible() {
		return Arrangement{}, false
	}
	return a, true
}

func saveArrangement(path string, a Arrangement) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
