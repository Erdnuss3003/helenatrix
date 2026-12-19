package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBackupDirectoryRejectsSymlinkEscape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation normally requires additional privilege")
	}
	api, _ := newTestAPI(t)
	configDir := t.TempDir()
	backupDir := t.TempDir()
	outside := t.TempDir()
	api.SetConfigPath(filepath.Join(configDir, "helenatrix.json"))
	api.SetBackupDir(backupDir)
	if err := os.Symlink(outside, filepath.Join(backupDir, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "helenatrix.json"), []byte(`{"backupDirectory":"escape"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := api.currentBackupDir(); err == nil {
		t.Fatal("backup directory symlink escape was accepted")
	}
}

func TestBackupArchiveListDownloadAndOperation(t *testing.T) {
	api, _ := newTestAPI(t)
	configDir := t.TempDir()
	backupDir := t.TempDir()
	api.SetConfigPath(filepath.Join(configDir, "helenatrix.json"))
	api.SetBackupDir(backupDir)
	name := "helenatrix-20260818-200000.tar.gz.enc"
	content := []byte("encrypted-backup")
	if err := os.WriteFile(filepath.Join(backupDir, name), content, 0o600); err != nil {
		t.Fatal(err)
	}

	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/backups", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), name) {
		t.Fatalf("list status=%d body=%s", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/backups/download?name="+name, nil))
	if response.Code != http.StatusOK || response.Body.String() != string(content) {
		t.Fatalf("download status=%d body=%q", response.Code, response.Body.String())
	}

	response = httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/backups/actions", strings.NewReader(`{"action":"verify","name":"`+name+`"}`))
	api.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("action status=%d body=%s", response.Code, response.Body.String())
	}
	var operation BackupOperation
	if err := json.Unmarshal(response.Body.Bytes(), &operation); err != nil {
		t.Fatal(err)
	}
	if operation.Action != "verify" || operation.Name != name || operation.Status != "pending" || len(operation.ID) != 32 {
		t.Fatalf("unexpected operation: %+v", operation)
	}
}

func TestBackupDownloadRejectsTraversal(t *testing.T) {
	api, _ := newTestAPI(t)
	api.SetBackupDir(t.TempDir())
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/backups/download?name=../secret", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestBackupArchiveListsUnencryptedArchive(t *testing.T) {
	api, _ := newTestAPI(t)
	backupDir := t.TempDir()
	api.SetBackupDir(backupDir)
	name := "helenatrix-20260819-130000.tar.gz"
	if err := os.WriteFile(filepath.Join(backupDir, name), []byte("plain-backup"), 0o600); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/backups", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"encrypted":false`) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestBackupArchiveUsesConfiguredSubdirectory(t *testing.T) {
	api, _ := newTestAPI(t)
	configDir := t.TempDir()
	backupDir := t.TempDir()
	api.SetConfigPath(filepath.Join(configDir, "helenatrix.json"))
	api.SetBackupDir(backupDir)
	if err := os.Mkdir(filepath.Join(backupDir, "offsite"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "helenatrix.json"), []byte(`{"backupDirectory":"offsite"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	name := "helenatrix-20260819-120000.tar.gz.enc"
	if err := os.WriteFile(filepath.Join(backupDir, "offsite", name), []byte("backup"), 0o640); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/backups", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), name) {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
