package api

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"helenatrix/internal/filestorage"
	"helenatrix/internal/tftp"
)

func TestStorageAPIAndSelectedFileListing(t *testing.T) {
	base := t.TempDir()
	download := filepath.Join(base, "download")
	upload := filepath.Join(base, "upload")
	srv, err := tftp.NewServer(tftp.Config{Root: download, UploadRoot: upload, Logger: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	registry, err := filestorage.Load(filepath.Join(base, "config", "storages.json"), download, upload)
	if err != nil {
		t.Fatal(err)
	}
	api := New("", srv, log.New(io.Discard, "", 0))
	api.SetStorageRegistry(registry)
	get := httptest.NewRecorder()
	api.Handler().ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/api/storages", nil))
	if get.Code != 200 || !bytes.Contains(get.Body.Bytes(), []byte("tftp-download")) {
		t.Fatalf("GET status=%d body=%s", get.Code, get.Body.String())
	}
	if !bytes.Contains(get.Body.Bytes(), []byte(`"rules":[]`)) {
		t.Fatalf("GET must encode an empty rule collection as [] instead of null: %s", get.Body.String())
	}
	body := `{"defaultAction":"deny","storages":[{"id":"tftp-download","name":"Downloads","path":"` + filepath.ToSlash(download) + `","enabled":true,"allowOverwrite":true},{"id":"tftp-upload","name":"Uploads","path":"` + filepath.ToSlash(upload) + `","enabled":true}],"rules":[{"id":"local","name":"Local","network":"127.0.0.1","storageId":"tftp-download","protocol":"tftp","operation":"download","action":"allow","priority":1,"enabled":true}]}`
	put := httptest.NewRecorder()
	api.Handler().ServeHTTP(put, httptest.NewRequest(http.MethodPut, "/api/storages", bytes.NewBufferString(body)))
	if put.Code != 200 {
		t.Fatalf("PUT status=%d body=%s", put.Code, put.Body.String())
	}
	if !bytes.Contains(put.Body.Bytes(), []byte(`"operations":["download"]`)) || bytes.Contains(put.Body.Bytes(), []byte(`"operation":`)) {
		t.Fatalf("legacy operation was not migrated to operations: %s", put.Body.String())
	}
	if !registry.Allowed("127.0.0.1", "tftp-download", "tftp", "download") || registry.Allowed("192.0.2.5", "tftp-download", "tftp", "download") {
		t.Fatal("persisted policy not applied")
	}
}

func TestConfigurationBackupIncludesStoragePolicy(t *testing.T) {
	base := t.TempDir()
	download := filepath.Join(base, "download")
	upload := filepath.Join(base, "upload")
	srv, err := tftp.NewServer(tftp.Config{Root: download, UploadRoot: upload, Logger: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	registry, err := filestorage.Load(filepath.Join(base, "config", "storages.json"), download, upload)
	if err != nil {
		t.Fatal(err)
	}
	api := New("", srv, log.New(io.Discard, "", 0))
	api.SetStorageRegistry(registry)
	api.SetConfigPath(filepath.Join(base, "config", "helenatrix.json"))
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/config/backup", bytes.NewBufferString(`{"interfaceLanguage":"de","users":[]}`)))
	if response.Code != 200 || !bytes.Contains(response.Body.Bytes(), []byte("storagePolicy:")) || !bytes.Contains(response.Body.Bytes(), []byte("tftp-download")) {
		t.Fatalf("status=%d backup=%s", response.Code, response.Body.String())
	}
}
