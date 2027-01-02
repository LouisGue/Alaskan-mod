package main

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type blob struct {
	URL    string `json:"url"`
	Path   string `json:"path,omitempty"`
	SHA1   string `json:"sha1,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	SHA512 string `json:"sha512,omitempty"`
	Size   int64  `json:"size"`
}

func (b blob) digest() (hash.Hash, string) {
	switch {
	case b.SHA512 != "":
		return sha512.New(), b.SHA512
	case b.SHA256 != "":
		return sha256.New(), b.SHA256
	default:
		return sha1.New(), b.SHA1
	}
}

func downloadURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch u.Host {
	case "cdn.modrinth.com", "piston-meta.mojang.com", "piston-data.mojang.com", "libraries.minecraft.net",
		"resources.download.minecraft.net", "meta.fabricmc.net", "maven.fabricmc.net", "github.com",
		"release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return true
	}
	return false
}

var packHTTP = &http.Client{Timeout: 4 * time.Minute, CheckRedirect: func(req *http.Request, previous []*http.Request) error {
	if len(previous) > 5 || !downloadURL(req.URL.String()) {
		return errors.New("redirection de téléchargement non autorisée")
	}
	return nil
}}

func getFile(ctx context.Context, address string) (*http.Response, error) {
	if !downloadURL(address) {
		return nil, errors.New("source de téléchargement non autorisée")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "LouisGue/AlaskanLauncher")
	resp, err := packHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s : HTTP %d", req.URL.Host, resp.StatusCode)
	}
	return resp, nil
}

func verified(path string, file blob) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() != file.Size {
		return false
	}
	reader, err := os.Open(path)
	if err != nil {
		return false
	}
	defer reader.Close()
	digest, expected := file.digest()
	_, err = io.Copy(digest, reader)
	return err == nil && hex.EncodeToString(digest.Sum(nil)) == expected
}

func fetchFile(ctx context.Context, target string, file blob) error {
	digest, expected := file.digest()
	if decoded, err := hex.DecodeString(expected); err != nil || len(decoded) != digest.Size() ||
		file.Size <= 0 || file.Size > 256<<20 {
		return errors.New("métadonnées de téléchargement invalides")
	}
	if verified(target, file) {
		return nil
	}
	if info, err := os.Lstat(target); err == nil && !info.Mode().IsRegular() {
		return errors.New("le fichier cible n'est pas un fichier normal")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(target), ".alaskan-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	resp, err := getFile(ctx, file.URL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	read, err := io.Copy(io.MultiWriter(temp, digest), io.LimitReader(resp.Body, file.Size+1))
	if err != nil {
		return err
	}
	if read != file.Size || hex.EncodeToString(digest.Sum(nil)) != expected {
		return fmt.Errorf("%s : fichier incomplet ou empreinte incorrecte", filepath.Base(target))
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return replaceFile(temp.Name(), target)
}

func joined(root, relative string) (string, error) {
	if strings.Contains(relative, `\`) || !filepath.IsLocal(filepath.FromSlash(relative)) {
		return "", errors.New("chemin de fichier invalide")
	}
	return filepath.Join(root, filepath.FromSlash(relative)), nil
}
