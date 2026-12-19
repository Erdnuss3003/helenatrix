package updatecheck

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckTransmitsVersionAndPersistentInstallationID(t *testing.T) {
	const id = "12345678-1234-1234-1234-123456789abc"
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if r.URL.Query().Get("current_version") != "v0.3.0.2" || r.Header.Get("X-Helenatrix-Installation-ID") != id {
			t.Errorf("missing instance identity/version: %s, %v", r.URL, r.Header)
		}
		w.WriteHeader(http.StatusConflict)
	}))
	defer server.Close()
	checker, err := NewSecure(Options{InstallationID: id, CurrentVersion: "v0.3.0.2", ManifestURL: server.URL + "/manifest.json", AllowHTTP: true, Token: "12345678901234567890123456789012", PublicKey: base64.StdEncoding.EncodeToString(make([]byte, ed25519.PublicKeySize))})
	if err != nil {
		t.Fatal(err)
	}
	checker.Check(context.Background())
	if !called {
		t.Fatal("no update request")
	}
}
