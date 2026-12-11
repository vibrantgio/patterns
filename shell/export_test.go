package shell

import (
	"gioui.org/layout"

	"github.com/vibrantgio/mvu"
)

// NewSentArrangement gives a SentArrangement whose frames give each
// message to post, because mvu collects a MessageOp only in a window.
func NewSentArrangement(post func(layout.Context, mvu.Message)) *SentArrangement {
	return &SentArrangement{post: post}
}

// WrapArrangementWrite puts wrap around the memory's write of the file.
func WrapArrangementWrite(m *ArrangementMemory, wrap func(a Arrangement, write func(Arrangement) error) error) {
	write := m.write
	m.write = func(a Arrangement) error { return wrap(a, write) }
}
