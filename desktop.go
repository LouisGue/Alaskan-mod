package main

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

var (
	background = color.NRGBA{R: 18, G: 28, B: 30, A: 255}
	paper      = color.NRGBA{R: 235, G: 240, B: 232, A: 255}
	sage       = color.NRGBA{R: 176, G: 196, B: 151, A: 255}
)

type desktopState struct {
	message string
	busy    bool
	handoff bool
}

type desktop struct {
	window        *app.Window
	app           launcher
	theme         *material.Theme
	mu            sync.Mutex
	state         desktopState
	play, account widget.Clickable
	session       *playSession
}

type playSession struct {
	windowClosed chan struct{}
	done         chan error
}

func runDesktop(launcher launcher) {
	go func() {
		message := "Première visite ? Ajoute ton compte avec « Gérer le compte Microsoft »."
		for {
			window := new(app.Window)
			window.Option(app.Title("Alaskan Launcher"), app.Size(unit.Dp(570), unit.Dp(515)),
				app.MinSize(unit.Dp(450), unit.Dp(450)))
			d := &desktop{window: window, app: launcher, theme: material.NewTheme()}
			d.state.message = message
			d.theme.Palette.Fg = paper
			d.theme.Palette.Bg = background
			d.theme.Palette.ContrastBg = sage
			d.theme.Palette.ContrastFg = background
			reopen, err := d.run()
			if reopen {
				message = "Session Prism terminée."
				if err != nil {
					message = err.Error()
				}
				continue
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			os.Exit(0)
		}
	}()
	app.Main()
}

func (d *desktop) change(update func(*desktopState)) {
	d.mu.Lock()
	update(&d.state)
	d.mu.Unlock()
	d.window.Invalidate()
}

func (d *desktop) message(text string) {
	d.change(func(s *desktopState) { s.message = text })
}

func (d *desktop) work(ctx context.Context, operation func(context.Context) error, success string) {
	d.change(func(s *desktopState) { s.busy = true })
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		err := operation(ctx)
		d.change(func(s *desktopState) {
			s.busy = false
			if err != nil {
				s.message = err.Error()
			} else {
				s.message = success
			}
		})
	}()
}

func (d *desktop) playWithWindowHandoff(ctx context.Context) {
	session := &playSession{windowClosed: make(chan struct{}), done: make(chan error, 1)}
	d.session = session
	d.change(func(s *desktopState) { s.busy = true })
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		handedOff := false
		err := d.app.runPrism(ctx, true, d.message, func(ctx context.Context) error {
			d.change(func(s *desktopState) { s.handoff = true })
			select {
			case <-session.windowClosed:
				handedOff = true
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
		session.done <- err
		if handedOff {
			return
		}
		d.change(func(s *desktopState) {
			if !s.handoff {
				s.busy = false
				if err != nil {
					s.message = err.Error()
				}
			}
		})
	}()
}

func (d *desktop) run() (bool, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var ops op.Ops
	var scroll layout.List
	scroll.Axis = layout.Vertical
	closingForPlay := false
	for {
		switch event := d.window.Event().(type) {
		case app.DestroyEvent:
			if closingForPlay && event.Err == nil {
				close(d.session.windowClosed)
				return true, <-d.session.done
			}
			return false, event.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, event)
			d.mu.Lock()
			state := d.state
			d.mu.Unlock()

			if state.handoff && !closingForPlay {
				closingForPlay = true
				d.window.Perform(system.ActionClose)
				continue
			}
			if !state.busy {
				switch {
				case d.play.Clicked(gtx):
					d.message("Préparation du pack Alaskan…")
					if closeWindowDuringPlay() {
						d.playWithWindowHandoff(ctx)
					} else {
						d.work(ctx, func(ctx context.Context) error {
							return d.app.runPrism(ctx, true, d.message, nil)
						}, "Session Prism terminée.")
					}
				case d.account.Clicked(gtx):
					d.work(ctx, func(ctx context.Context) error {
						return d.app.runPrism(ctx, false, d.message, nil)
					}, "Prism est fermé. Si tu as ajouté ton compte, clique sur Jouer.")
				}
			}
			paint.Fill(gtx.Ops, background)
			layout.UniformInset(unit.Dp(30)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return d.draw(gtx, state, &scroll)
			})
			event.Frame(gtx.Ops)
		}
	}
}

func (d *desktop) draw(gtx layout.Context, state desktopState, scroll *layout.List) layout.Dimensions {
	th := d.theme
	rows := []layout.Widget{
		material.Body2(th, "MINECRAFT · FABRIC · 30 MODS").Layout,
		material.H2(th, "Alaskan").Layout,
		material.Body1(th, "Ton instance Minecraft "+minecraftVersion+". Alaskan est mis à jour depuis GitHub avant de jouer.").Layout,
		material.Body1(th, state.message).Layout,
	}
	actions := []struct {
		button *widget.Clickable
		label  string
	}{
		{&d.play, "Jouer"},
		{&d.account, "Gérer le compte Microsoft"},
	}
	for _, action := range actions {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			if state.busy {
				gtx = gtx.Disabled()
			}
			return material.Button(th, action.button, action.label).Layout(gtx)
		})
	}
	return scroll.Layout(gtx, len(rows), func(gtx layout.Context, index int) layout.Dimensions {
		return layout.Inset{Bottom: unit.Dp(9)}.Layout(gtx, rows[index])
	})
}
