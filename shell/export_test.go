package shell

import (
	"gioui.org/layout"

	"github.com/vibrantgio/mvu"
)

// The frames give each message to post, because mvu collects a MessageOp only
// in a window.
func NewSentArrangement(post func(layout.Context, mvu.Message)) *SentArrangement {
	return &SentArrangement{post: post}
}

func IsWindowClosed(msg ArrangementMessage) bool { return msg.kind == windowClosed }

func WrapArrangementWrite(m *ArrangementMemory, wrap func(a Arrangement, write func(Arrangement) error) error) {
	write := m.write
	m.write = func(a Arrangement) error { return wrap(a, write) }
}
