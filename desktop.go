package main

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"sync"
	"time"

	"gioui.org/app"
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
	code    deviceCode
	account gameAccount
}

type desktop struct {
	window                           *app.Window
	app                              launcher
	theme                            *material.Theme
	mu                               sync.Mutex
	state                            desktopState
	play, install, signIn, microsoft widget.Clickable
	clientID                         widget.Editor
}

func runDesktop(launcher launcher) {
	go func() {
		window := new(app.Window)
		window.Option(app.Title("Alaskan Launcher"), app.Size(unit.Dp(570), unit.Dp(515)),
			app.MinSize(unit.Dp(450), unit.Dp(450)))
		d := &desktop{window: window, app: launcher, theme: material.NewTheme()}
		d.state.message = "Installe le pack ou connecte ton compte Minecraft Java pour jouer."
		d.clientID.SingleLine = true
		d.clientID.SetText(launcher.clientID)
		d.theme.Palette.Fg = paper
		d.theme.Palette.Bg = background
		d.theme.Palette.ContrastBg = sage
		d.theme.Palette.ContrastFg = background
		if err := d.run(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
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

func (d *desktop) showMicrosoftCode(code deviceCode, open func(string) error) {
	d.change(func(s *desktopState) {
		s.code = code
		s.message = "Entre ce code sur la page officielle Microsoft."
	})
	if err := open(code.VerificationURI); err != nil {
		d.message("Impossible d’ouvrir le navigateur. Ouvre manuellement le lien ci-dessous et saisis le code.")
	}
}

func (d *desktop) work(ctx context.Context, operation func(context.Context) error, success string) {
	d.change(func(s *desktopState) { s.busy = true })
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		err := operation(ctx)
		d.change(func(s *desktopState) {
			s.busy = false
			s.code = deviceCode{}
			if err != nil {
				s.message = err.Error()
			} else {
				s.message = success
			}
		})
	}()
}

func (d *desktop) run() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var ops op.Ops
	var scroll layout.List
	scroll.Axis = layout.Vertical
	for {
		switch event := d.window.Event().(type) {
		case app.DestroyEvent:
			return event.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, event)
			d.mu.Lock()
			state := d.state
			d.mu.Unlock()

			if !state.busy {
				switch {
				case d.signIn.Clicked(gtx):
					id := d.clientID.Text()
					d.message("Demande de connexion à Microsoft…")
					d.work(ctx, func(ctx context.Context) error {
						account, err := signIn(ctx, id, func(code deviceCode) {
							d.showMicrosoftCode(code, openBrowser)
						})
						if err == nil {
							d.change(func(s *desktopState) { s.account = account })
						}
						return err
					}, "Compte Minecraft connecté.")
				case d.install.Clicked(gtx):
					d.work(ctx, func(ctx context.Context) error { return d.app.install(ctx, d.message) }, "Les 30 mods du pack sont installés.")
				case state.account.AccessToken != "" && d.play.Clicked(gtx):
					d.work(ctx, func(ctx context.Context) error { return d.app.play(ctx, state.account, d.message) }, "Minecraft a démarré.")
				}
			}
			if state.code.UserCode != "" && d.microsoft.Clicked(gtx) {
				if err := openBrowser(state.code.VerificationURI); err != nil {
					d.message("Ouvre la page Microsoft affichée ci-dessus dans ton navigateur.")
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
		material.Body1(th, "Launcher autonome pour Minecraft 26.4.1").Layout,
		material.Body1(th, state.message).Layout,
	}
	if state.code.UserCode != "" {
		rows = append(rows, material.H4(th, state.code.UserCode).Layout,
			material.Body2(th, state.code.VerificationURI).Layout,
			material.Button(th, &d.microsoft, "Rouvrir la page Microsoft").Layout)
	}
	if state.account.Name != "" {
		rows = append(rows, material.Body1(th, "Compte : "+state.account.Name).Layout)
	}
	if !publicClientID.MatchString(d.app.clientID) && state.account.Name == "" && state.code.UserCode == "" {
		rows = append(rows, material.Body2(th, "Cette bêta nécessite le Client ID de l’application Alaskan approuvé par Minecraft Services.").Layout,
			material.Editor(th, &d.clientID, "Client ID public de l’application Alaskan").Layout)
	}
	actions := []struct {
		button  *widget.Clickable
		label   string
		enabled bool
	}{
		{&d.signIn, "Connecter Minecraft", !state.busy},
		{&d.install, "Installer les mods", !state.busy},
		{&d.play, "Mettre à jour et jouer", !state.busy && state.account.AccessToken != ""},
	}
	for _, action := range actions {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			if !action.enabled {
				gtx = gtx.Disabled()
			}
			return material.Button(th, action.button, action.label).Layout(gtx)
		})
	}
	return scroll.Layout(gtx, len(rows), func(gtx layout.Context, index int) layout.Dimensions {
		return layout.Inset{Bottom: unit.Dp(9)}.Layout(gtx, rows[index])
	})
}
