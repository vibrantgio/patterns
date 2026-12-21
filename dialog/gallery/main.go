package main

import (
	"fmt"
	"image"
	"log"
	"os"
	"sync"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/components/button"
	"github.com/vibrantgio/mvu/stream"
	"github.com/vibrantgio/patterns/dialog"
	vgcolor "github.com/vibrantgio/theme/color"
	"github.com/vibrantgio/theme/theme"
	"github.com/vibrantgio/theme/tokens"
	"github.com/vibrantgio/theme/typeset"
)

func main() {
	go func() {
		w := new(app.Window)
		w.Option(
			app.Title("Patterns — Dialog (decision)"),
			app.Size(unit.Dp(560), unit.Dp(440)),
		)
		if err := run(w); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

type demo struct {
	win    *app.Window
	shaper *text.Shaper

	openObserver rx.Observer[bool]
	openBtn      layout.Widget

	// Footer action clickables — caller-owned so they double as the actions'
	// focus tags (passed to the dialog via Props.ActionFocusTags).
	cancelClk widget.Clickable
	okClk     widget.Clickable

	mu           sync.Mutex
	dialogWidget layout.Widget
	closes       int
}

func run(w *app.Window) error {
	shaper := tokens.DefaultTypography.Shaper()
	d := &demo{win: w, shaper: shaper}

	// Static theme — emits once synchronously, so .First() returns immediately.
	th := rx.Of(theme.Default())

	// The seed matters: a subscriber sees false the moment it subscribes, so the
	// dialog's CombineLatest fires on the first frame instead of waiting for an
	// emission.
	var openObs rx.Observable[bool]
	d.openObserver, openObs = stream.Value(false)

	var err error
	d.openBtn, err = button.Button(th, button.Props{
		Title:   "Open dialog",
		Shaper:  shaper,
		OnClick: func(_ layout.Context) { d.openObserver.Next(true); w.Invalidate() },
	}).First()
	if err != nil {
		return err
	}

	closeDialog := func() {
		d.mu.Lock()
		d.closes++
		d.mu.Unlock()
		d.openObserver.Next(false)
		w.Invalidate()
	}

	cancelBtn, err := button.Button(th, button.Props{
		Title:     "Cancel",
		Emphasis:  button.Tonal,
		Shaper:    shaper,
		Clickable: &d.cancelClk,
		OnClick:   func(_ layout.Context) { closeDialog() },
	}).First()
	if err != nil {
		return err
	}
	okBtn, err := button.Button(th, button.Props{
		Title:     "OK",
		Shaper:    shaper,
		Clickable: &d.okClk,
		OnClick:   func(_ layout.Context) { closeDialog() },
	}).First()
	if err != nil {
		return err
	}

	dialogObs := dialog.Dialog(th, dialog.Props{
		Open:            openObs,
		Title:           "Confirm action",
		Body:            d.body,
		Actions:         []layout.Widget{cancelBtn, okBtn},
		ActionFocusTags: []event.Tag{&d.cancelClk, &d.okClk},
		Decision: &dialog.Decision{
			Confirm: func(_ layout.Context) { closeDialog() },
			Cancel:  func(_ layout.Context) { closeDialog() },
		},
		Shaper:  shaper,
		OnClose: func(_ layout.Context) { closeDialog() },
	})
	sub := dialogObs.Subscribe(rx.GoroutineContext(), func(mw layout.Widget, _ error, done bool) {
		if !done && mw != nil {
			d.mu.Lock()
			d.dialogWidget = mw
			d.mu.Unlock()
			w.Invalidate()
		}
	})
	defer sub.Unsubscribe()

	d.openObserver.Next(true)

	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			d.frame(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

func (d *demo) body(gtx layout.Context) layout.Dimensions {
	fg := vgcolor.Flatten(tokens.PlatformLight.SecondaryLabel, tokens.PlatformLight.WindowBackground)
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: fg}.Add(gtx.Ops)
	mat := m.Stop()
	role := tokens.DefaultTypography.Body
	lbl := widget.Label{}
	return lbl.Layout(gtx, d.shaper, typeset.FontOn(gtx, role, font.Normal, fg), unit.Sp(role.Size),
		"This is a decision dialog, so it has no close ×: the footer answers it. "+
			"Tab cycles the focus ring Cancel → OK → Cancel; Space activates the "+
			"focused button; Return takes the default (OK) from wherever focus is; "+
			"Escape is Cancel. Clicking the dimmed backdrop does nothing.",
		mat)
}

func (d *demo) frame(gtx layout.Context) layout.Dimensions {
	paint.FillShape(gtx.Ops, tokens.PlatformLight.WindowBackground, clip.Rect{Max: gtx.Constraints.Max}.Op())
	gtx = typeset.WithFill(gtx, tokens.PlatformLight.WindowBackground)

	layout.Inset{Top: unit.Dp(28), Left: unit.Dp(28), Right: unit.Dp(28)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = gtx.Dp(unit.Dp(180))
				return d.openBtn(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(0, gtx.Dp(unit.Dp(12)))}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d.mu.Lock()
				n := d.closes
				d.mu.Unlock()
				fg := vgcolor.Flatten(tokens.PlatformLight.Label, tokens.PlatformLight.WindowBackground)
				m := op.Record(gtx.Ops)
				paint.ColorOp{Color: fg}.Add(gtx.Ops)
				mat := m.Stop()
				role := tokens.DefaultTypography.SystemFont
				lbl := widget.Label{MaxLines: 1}
				return lbl.Layout(gtx, d.shaper, typeset.FontOn(gtx, role, font.Normal, fg), unit.Sp(role.Size),
					fmt.Sprintf("Dismissed %d time(s)", n), mat)
			}),
		)
	})

	d.mu.Lock()
	mw := d.dialogWidget
	d.mu.Unlock()
	if mw != nil {
		mw(gtx)
	}
	return layout.Dimensions{Size: gtx.Constraints.Max}
}
