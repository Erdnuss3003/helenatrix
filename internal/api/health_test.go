package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"helenatrix/internal/filestorage"
)

func TestHealthLiveOnlyChecksGoProcess(t *testing.T) {
	api, _ := newTestAPI(t)
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/health/live", nil))
	if response.Code != http.StatusOK || !json.Valid(response.Body.Bytes()) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestHealthSeparatesListenersAndStorageVolumes(t *testing.T) {
	api, _ := newTestAPI(t)
	root := t.TempDir()
	registry, err := filestorage.Load(
		filepath.Join(root, "storages.json"),
		filepath.Join(root, "downloads"),
		filepath.Join(root, "uploads"),
	)
	if err != nil {
		t.Fatal(err)
	}
	api.SetStorageRegistry(registry)

	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var payload healthResponse
	if err = json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"goApi", "tftpListener", "ftpListener", "sftpListener", "storageVolumes"} {
		if _, exists := payload.Checks[name]; !exists {
			t.Fatalf("health response is missing %s: %+v", name, payload.Checks)
		}
	}
	if payload.Checks["storageVolumes"].Status != "healthy" {
		t.Fatalf("storage health=%+v", payload.Checks["storageVolumes"])
	}
	if matches, _ := filepath.Glob(filepath.Join(root, "downloads", ".helenatrix-health-*")); len(matches) != 0 {
		t.Fatalf("write probe was not removed: %v", matches)
	}
}

func TestStorageHealthDetectsMissingEnabledVolume(t *testing.T) {
	api, _ := newTestAPI(t)
	root := t.TempDir()
	downloads := filepath.Join(root, "downloads")
	registry, err := filestorage.Load(filepath.Join(root, "storages.json"), downloads, filepath.Join(root, "uploads"))
	if err != nil {
		t.Fatal(err)
	}
	api.SetStorageRegistry(registry)
	if err = os.RemoveAll(downloads); err != nil {
		t.Fatal(err)
	}
	status, _ := api.storageHealth()
	if status != "unhealthy" {
		t.Fatalf("storage status=%s, want unhealthy", status)
	}
}
