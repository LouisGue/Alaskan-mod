package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"
)

//go:embed ui/*
var ui embed.FS

func serveLauncher(app launcher, selected string, noBrowser bool) error {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	var key [24]byte
	if _, err := rand.Read(key[:]); err != nil {
		return err
	}
	host := listener.Addr().String()
	prefix := "/" + hex.EncodeToString(key[:]) + "/"
	origin := "http://" + host
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 130 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	work := make(chan struct{}, 1)
	shutdown := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}
	server.Handler = interfaceHandler(app, selected, host, prefix, origin, work, shutdown)
	address := origin + prefix
	fmt.Println(address)
	if !noBrowser {
		if err := openBrowser(address); err != nil {
			fmt.Println("Ouvre l'adresse ci-dessus dans ton navigateur.")
		}
	}
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func interfaceHandler(app launcher, selected, host, prefix, origin string, work chan struct{}, closeUI func()) http.Handler {
	files, _ := fs.Sub(ui, "ui")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		if r.Host != host || !strings.HasPrefix(r.URL.Path, prefix) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.NotFound(w, r)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, prefix)
		switch {
		case r.Method == http.MethodGet && path == "api/instances":
			all, err := instances(app.root)
			if err != nil {
				jsonResponse(w, 422, map[string]string{"error": err.Error()})
				return
			}
			preferred, _ := findInstance(all, selected)
			jsonResponse(w, 200, map[string]any{"instances": all, "selected": preferred.ID})
		case r.Method == http.MethodPost && (path == "api/action" || path == "api/quit"):
			media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if r.Header.Get("Origin") != origin || media != "application/json" {
				http.Error(w, "Requête non autorisée", http.StatusForbidden)
				return
			}
			select {
			case work <- struct{}{}:
				defer func() { <-work }()
			default:
				jsonResponse(w, 409, map[string]string{"error": "Une opération est déjà en cours"})
				return
			}
			if path == "api/quit" {
				jsonResponse(w, 200, map[string]string{"message": "Launcher fermé"})
				go closeUI()
				return
			}
			var data struct {
				Action   string `json:"action"`
				Instance string `json:"instance"`
			}
			r.Body = http.MaxBytesReader(w, r.Body, 4096)
			decoder := json.NewDecoder(r.Body)
			decoder.DisallowUnknownFields()
			if decoder.Decode(&data) != nil || data.Instance == "" || decoder.Decode(new(any)) != io.EOF {
				jsonResponse(w, 400, map[string]string{"error": "Requête invalide"})
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
			defer cancel()
			message, err := app.perform(ctx, data.Instance, data.Action)
			if err != nil {
				jsonResponse(w, 422, map[string]string{"error": err.Error()})
				return
			}
			jsonResponse(w, 200, map[string]string{"message": message})
		case r.Method == http.MethodGet && (path == "" || path == "app.js" || path == "style.css" || path == "mountains.svg"):
			if path == "" {
				path = "index.html"
			}
			http.ServeFileFS(w, r, files, path)
		default:
			http.NotFound(w, r)
		}
	})
}

func jsonResponse(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
