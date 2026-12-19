package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"helenatrix/internal/updatecheck"
)

func TestDashboardStatusUsesCachedUpdateSummary(t *testing.T) {
	var requests atomic.Int32
	source := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer source.Close()
	checker, err := updatecheck.NewSecure(updatecheck.Options{
		CurrentVersion: "v0.6.0.5", ManifestURL: source.URL,
		Token: strings.Repeat("a", 32), PublicKey: base64.StdEncoding.EncodeToString(make([]byte, 32)), Client: source.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checker.Check(context.Background()); err == nil {
		t.Fatal("expected failed source check")
	}
	api, _ := newTestAPI(t)
	api.SetUpdateChecker(checker)
	for range 3 {
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/status", nil))
		var payload struct {
			Update updatecheck.Summary `json:"update"`
		}
		if response.Code != http.StatusOK {
			t.Fatalf("status %d", response.Code)
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if !payload.Update.CheckFailed || payload.Update.UpdateAvailable || payload.Update.LastAttemptAt.IsZero() {
			t.Fatalf("unexpected cached summary: %+v", payload.Update)
		}
	}
	if requests.Load() != 1 {
		t.Fatalf("dashboard contacted update server: %d requests", requests.Load())
	}
}
