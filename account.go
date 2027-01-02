package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// The public client ID belongs to this launcher. No client secret is needed for device flow.
var msaClientID string

var publicClientID = regexp.MustCompile(`^[0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

const microsoftOAuth = "https://login.microsoftonline.com/consumers/oauth2/v2.0/"
const minecraftServices = "https://api.minecraftservices.com"

var authHTTP = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
	return errors.New("redirection d'authentification inattendue")
}}

type gameAccount struct {
	Name, UUID, AccessToken, XUID, ClientID string
}

type deviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	Interval        int    `json:"interval"`
	ExpiresIn       int    `json:"expires_in"`
}

// OAuth device flow: https://learn.microsoft.com/entra/identity-platform/v2-oauth2-device-code
func signIn(ctx context.Context, clientID string, showCode func(deviceCode)) (gameAccount, error) {
	clientID = strings.TrimSpace(clientID)
	if !publicClientID.MatchString(clientID) {
		return gameAccount{}, errors.New("Saisis le Client ID public de l’application Alaskan avant de connecter ton compte.")
	}
	var code deviceCode
	status, err := authRequest(ctx, http.MethodPost, microsoftOAuth+"devicecode", "application/x-www-form-urlencoded", "",
		strings.NewReader(url.Values{"client_id": {clientID}, "scope": {"XboxLive.signin"}}.Encode()), &code)
	if err != nil {
		return gameAccount{}, err
	}
	if status != 200 || code.DeviceCode == "" || code.UserCode == "" || code.ExpiresIn <= 0 ||
		!(code.VerificationURI == "https://www.microsoft.com/link" || code.VerificationURI == "https://microsoft.com/devicelogin" ||
			code.VerificationURI == "https://www.microsoft.com/devicelogin") {
		return gameAccount{}, fmt.Errorf("Microsoft n’a pas émis de code de connexion utilisable (HTTP %d)", status)
	}
	showCode(code)
	ctx, cancel := context.WithTimeout(ctx, time.Duration(min(code.ExpiresIn, 900))*time.Second)
	defer cancel()
	interval := time.Duration(max(5, code.Interval)) * time.Second
	for {
		select {
		case <-ctx.Done():
			return gameAccount{}, errors.New("Le code de connexion a expiré ou la connexion a été annulée")
		case <-time.After(interval):
		}
		var token struct {
			AccessToken string `json:"access_token"`
			Error       string `json:"error"`
		}
		status, err := authRequest(ctx, http.MethodPost, microsoftOAuth+"token", "application/x-www-form-urlencoded", "",
			strings.NewReader(url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"},
				"client_id": {clientID}, "device_code": {code.DeviceCode}}.Encode()), &token)
		if err != nil {
			return gameAccount{}, err
		}
		if status == 200 && token.AccessToken != "" {
			return minecraftAccount(ctx, clientID, token.AccessToken)
		}
		switch token.Error {
		case "authorization_pending":
		case "slow_down":
			interval += 5 * time.Second
		case "authorization_declined", "access_denied":
			return gameAccount{}, errors.New("Connexion Microsoft refusée")
		case "expired_token":
			return gameAccount{}, errors.New("Le code de connexion Microsoft a expiré")
		default:
			return gameAccount{}, fmt.Errorf("La connexion Microsoft a échoué (HTTP %d)", status)
		}
	}
}

type xboxToken struct {
	Token         string
	DisplayClaims struct {
		XUI []struct {
			UHS string `json:"uhs"`
			XID string `json:"xid"`
		} `json:"xui"`
	}
}

func minecraftAccount(ctx context.Context, clientID, microsoftToken string) (gameAccount, error) {
	var xbl xboxToken
	status, err := authJSON(ctx, "https://user.auth.xboxlive.com/user/authenticate", map[string]any{
		"Properties":   map[string]string{"AuthMethod": "RPS", "SiteName": "user.auth.xboxlive.com", "RpsTicket": "d=" + microsoftToken},
		"RelyingParty": "http://auth.xboxlive.com", "TokenType": "JWT",
	}, &xbl)
	if err != nil || status != 200 || xbl.Token == "" {
		return gameAccount{}, errors.New("Connexion Xbox Live impossible. Vérifie que le compte dispose d’un profil Xbox")
	}
	var xsts xboxToken
	status, err = authJSON(ctx, "https://xsts.auth.xboxlive.com/xsts/authorize", map[string]any{
		"Properties":   map[string]any{"SandboxId": "RETAIL", "UserTokens": []string{xbl.Token}},
		"RelyingParty": "rp://api.minecraftservices.com/", "TokenType": "JWT",
	}, &xsts)
	if err != nil || status != 200 || xsts.Token == "" || len(xsts.DisplayClaims.XUI) == 0 || xsts.DisplayClaims.XUI[0].UHS == "" {
		return gameAccount{}, errors.New("Xbox n’a pas autorisé ce compte à utiliser Minecraft Java")
	}
	user := xsts.DisplayClaims.XUI[0]
	var minecraft struct {
		AccessToken string `json:"access_token"`
	}
	status, err = authJSON(ctx, minecraftServices+"/authentication/login_with_xbox",
		map[string]string{"identityToken": "XBL3.0 x=" + user.UHS + ";" + xsts.Token}, &minecraft)
	if status == http.StatusForbidden {
		return gameAccount{}, errors.New("Minecraft Services refuse l’identifiant Microsoft d’Alaskan (HTTP 403). L’application doit être autorisée pour Minecraft Java")
	}
	if err != nil || status != 200 || minecraft.AccessToken == "" {
		return gameAccount{}, errors.New("Impossible d’obtenir la session Minecraft Java")
	}
	var profile struct{ ID, Name string }
	status, err = authRequest(ctx, http.MethodGet, minecraftServices+"/minecraft/profile", "", minecraft.AccessToken, nil, &profile)
	if err != nil || status != 200 || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(profile.ID) ||
		!regexp.MustCompile(`^[A-Za-z0-9_]{1,16}$`).MatchString(profile.Name) {
		return gameAccount{}, errors.New("Aucun profil Minecraft Java valide n’a été trouvé pour ce compte")
	}
	return gameAccount{Name: profile.Name, UUID: profile.ID, AccessToken: minecraft.AccessToken, XUID: user.XID, ClientID: clientID}, nil
}

func authJSON(ctx context.Context, endpoint string, payload, result any) (int, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	return authRequest(ctx, http.MethodPost, endpoint, "application/json", "", bytes.NewReader(raw), result)
}

func authRequest(ctx context.Context, method, endpoint, contentType, token string, body io.Reader, result any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := authHTTP.Do(req)
	if err != nil {
		return 0, errors.New("Service de connexion Microsoft ou Minecraft inaccessible")
	}
	defer resp.Body.Close()
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(result)
	return resp.StatusCode, err
}
