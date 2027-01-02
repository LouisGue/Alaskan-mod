package main

import (
	"errors"
	"strings"
	"testing"

	"gioui.org/app"
)

func TestMicrosoftCodeOpensBrowserAndKeepsManualFallback(t *testing.T) {
	code := deviceCode{UserCode: "TEST-CODE", VerificationURI: "https://www.microsoft.com/devicelogin"}
	for _, browserErr := range []error{nil, errors.New("no browser")} {
		d := &desktop{window: new(app.Window)}
		var opened string
		d.showMicrosoftCode(code, func(address string) error {
			opened = address
			return browserErr
		})
		if opened != code.VerificationURI {
			t.Errorf("page demandée : %q, attendue : %q", opened, code.VerificationURI)
		}
		if d.state.code != code {
			t.Fatal("le code et le lien doivent rester visibles dans la fenêtre")
		}
		if browserErr != nil && !strings.Contains(d.state.message, "manuellement") {
			t.Fatal("l'échec d'ouverture doit indiquer comment continuer manuellement")
		}
	}
}
