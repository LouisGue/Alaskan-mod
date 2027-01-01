package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInterfaceOnlyOnItsOwnOrigin(t *testing.T) {
	const origin = "http://127.0.0.1:39123"
	const route = "/test-key/"
	closeCalls := make(chan struct{}, 1)
	handler := interfaceHandler(launcher{}, "", "127.0.0.1:39123", route, origin, make(chan struct{}, 1), func() {
		closeCalls <- struct{}{}
	})
	for _, test := range []struct {
		method, target, requestOrigin string
		code                          int
	}{
		{"GET", origin + route, "", 200},
		{"GET", origin + "/api/instances", "", 404},
		{"GET", "http://wrong.local" + route, "", 404},
		{"POST", origin + route + "api/quit", "https://example.com", 403},
		{"POST", origin + route + "api/action", origin, 400},
	} {
		req := httptest.NewRequest(test.method, test.target, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", test.requestOrigin)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != test.code {
			t.Errorf("%s %s a répondu %d, attendu %d", test.method, test.target, response.Code, test.code)
		}
		if response.Header().Get("Content-Security-Policy") == "" {
			t.Error("politique de contenu absente")
		}
	}
	select {
	case <-closeCalls:
		t.Fatal("une requête non autorisée a fermé le launcher")
	default:
	}
}
