package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupStatusPersistsAndCanBeRead(t *testing.T) {
	api, _ := newTestAPI(t)
	api.SetConfigPath(filepath.Join(t.TempDir(), "helenatrix.json"))
	form := url.Values{
		"kind":      {"backup"},
		"status":    {"failed"},
		"timestamp": {"2026-08-18T20:00:00Z"},
		"message":   {"database dump failed"},
	}
	request := httptest.NewRequest(http.MethodPost, "/api/backup-status", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("post status=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/backup-status", nil))
	var status BackupStatus
	if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.Backup.Status != "failed" || status.Backup.Message != "database dump failed" || status.Backup.Timestamp.IsZero() {
		t.Fatalf("unexpected backup status: %+v", status)
	}
}

func TestBackupStatusRejectsInvalidTask(t *testing.T) {
	api, _ := newTestAPI(t)
	form := url.Values{"kind": {"invalid"}, "status": {"success"}, "timestamp": {"2026-08-18T20:00:00Z"}}
	request := httptest.NewRequest(http.MethodPost, "/api/backup-status", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
