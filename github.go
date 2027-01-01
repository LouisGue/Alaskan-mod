package main

import (
	"context"
	"encoding/hex"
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

const repo = "LouisGue/Alaskan-mod"
const maxJar = 128 << 20

var jarName = regexp.MustCompile(`^alaskan-mod-(?:[0-9]+\.[0-9]+\.[0-9]+[-+.A-Za-z0-9_]*|managed)\.jar$`)

type asset struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
	tag    string
}

type release struct {
	Tag        string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []asset `json:"assets"`
}

type source interface {
	latest(context.Context) (asset, error)
	download(context.Context, asset, io.Writer) error
}

type github struct{}

var githubClient = &http.Client{
	Timeout: 2 * time.Minute,
	CheckRedirect: func(request *http.Request, via []*http.Request) error {
		switch request.URL.Host {
		case "github.com", "api.github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
			if request.URL.Scheme == "https" && len(via) < 6 {
				return nil
			}
		}
		return errors.New("redirection de téléchargement GitHub inattendue")
	},
}

func githubGet(ctx context.Context, address string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "AlaskanLauncher/1.0")
	if request.URL.Host == "api.github.com" {
		request.Header.Set("Accept", "application/vnd.github+json")
	}
	response, err := githubClient.Do(request)
	if err != nil {
		return nil, errors.New("GitHub est inaccessible. Vérifie ta connexion et réessaie")
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		switch response.StatusCode {
		case 404:
			return nil, errors.New("Aucune release publique accessible sur " + repo)
		case 403, 429:
			return nil, errors.New("GitHub limite les requêtes. Réessaie plus tard ou lance la version installée")
		}
		return nil, fmt.Errorf("GitHub a répondu HTTP %d", response.StatusCode)
	}
	return response, nil
}

func (github) latest(ctx context.Context) (asset, error) {
	resp, err := githubGet(ctx, "https://api.github.com/repos/"+repo+"/releases/latest")
	if err != nil {
		return asset{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil {
		return asset{}, errors.New("Lecture de la release GitHub interrompue")
	}
	var rel release
	if len(raw) > 2<<20 || json.Unmarshal(raw, &rel) != nil || rel.Draft || rel.Prerelease {
		return asset{}, errors.New("Réponse de release GitHub invalide")
	}
	var selected asset
	for _, file := range rel.Assets {
		if !jarName.MatchString(file.Name) || file.Name == "alaskan-mod-managed.jar" {
			continue
		}
		if selected.ID != 0 {
			return asset{}, errors.New("La release contient plusieurs JAR Alaskan")
		}
		selected = file
	}
	hash, ok := strings.CutPrefix(selected.Digest, "sha256:")
	decoded, hashErr := hex.DecodeString(hash)
	if selected.ID <= 0 || selected.Size <= 0 || selected.Size > maxJar || !ok || hashErr != nil || len(decoded) != 32 {
		return asset{}, errors.New("La release " + rel.Tag + " ne contient aucun JAR Alaskan avec une empreinte SHA-256 valide")
	}
	selected.Digest = strings.ToLower(hash)
	if _, ok := parseVersion(strings.TrimPrefix(rel.Tag, "v")); !ok {
		return asset{}, errors.New("La release GitHub n'a pas un tag de version Alaskan")
	}
	selected.tag = rel.Tag
	return selected, nil
}

func (github) download(ctx context.Context, file asset, writer io.Writer) error {
	resp, err := githubGet(ctx, "https://github.com/"+repo+"/releases/download/"+url.PathEscape(file.tag)+"/"+url.PathEscape(file.Name))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	count, writeErr := io.Copy(writer, io.LimitReader(resp.Body, file.Size+1))
	if writeErr != nil {
		return writeErr
	}
	if count > file.Size {
		return errors.New("Le JAR dépasse la taille annoncée par GitHub")
	}
	if count != file.Size {
		return errors.New("Le téléchargement du JAR est incomplet")
	}
	return nil
}
