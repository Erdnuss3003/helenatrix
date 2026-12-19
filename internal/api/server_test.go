package api

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"helenatrix/internal/tftp"
)

func newTestAPI(t *testing.T) (*Server, *tftp.Server) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "image.bin"), []byte("test"), 0o600); err != nil {
		t.Fatal(err)
	}
	tftpServer, err := tftp.NewServer(tftp.Config{Root: root, Logger: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	return New("127.0.0.1:0", tftpServer, log.New(io.Discard, "", 0)), tftpServer
}

func TestStatusEndpoint(t *testing.T) {
	api, _ := newTestAPI(t)
	request := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	var payload struct {
		TFTP struct {
			Running  bool `json:"running"`
			ReadOnly bool `json:"readOnly"`
		} `json:"tftp"`
		Transfers struct {
			Active int `json:"active"`
		} `json:"transfers"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.TFTP.Running || !payload.TFTP.ReadOnly || payload.Transfers.Active != 0 {
		t.Fatalf("unexpected payload: %+v", payload)
	}
}

func TestNoUpdateOrLicenseRoutes(t *testing.T) {
	api, _ := newTestAPI(t)
	handler := api.Handler()
	for _, path := range []string{"/api/update", "/api/update/stage", "/api/update/install", "/api/license", "/api/telemetry"} {
		for _, method := range []string{"GET", "POST"} {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code != http.StatusNotFound {
				t.Fatalf("%s %s: %d", method, path, w.Code)
			}
		}
	}
}

func TestLegacyUpdateScheduleIsDiscarded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"updateCheckEnabled":true,"updateCheckTime":"12:30","updateCheckOnStartup":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadBackupAutomation(path)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(cfg)
	if err != nil || bytes.Contains(body, []byte("updateCheck")) {
		t.Fatal("legacy update settings were not discarded")
	}
}

func TestMetricsEndpoint(t *testing.T) {
	api, _ := newTestAPI(t)
	request := httptest.NewRequest(http.MethodGet, "/api/metrics", nil)
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var payload struct {
		Current struct {
			MemoryBytes uint64 `json:"memoryBytes"`
		} `json:"current"`
		History []json.RawMessage `json:"history"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Current.MemoryBytes == 0 || len(payload.History) == 0 {
		t.Fatalf("unexpected metrics payload: %s", response.Body.String())
	}
}

func TestRemovedLoadtestEndpointIsNotExposed(t *testing.T) {
	api, _ := newTestAPI(t)
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, httptest.NewRequest(method, "/api/loadtest", nil))
		if response.Code != http.StatusNotFound {
			t.Fatalf("%s /api/loadtest status=%d, want 404", method, response.Code)
		}
	}
}

func TestConfigurationEndpointAppliesAndPersists(t *testing.T) {
	api, tftpServer := newTestAPI(t)
	configPath := filepath.Join(t.TempDir(), "config", "helenatrix.json")
	api.SetConfigPath(configPath)

	probe, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	port := probe.LocalAddr().(*net.UDPAddr).Port
	_ = probe.Close()
	uploadRoot := filepath.Join(t.TempDir(), "tftp-uploads")
	body := strings.NewReader(fmt.Sprintf(`{"webProtocol":"https","uploadPath":%q,"uploadsEnabled":true,"listenAddress":"127.0.0.1","port":%d,"maxTransfers":75,"timeoutSeconds":4,"retries":6,"globalRateLimitMib":12,"connectionRateLimitMib":3,"accessDefault":"deny","accessRules":[{"action":"allow","network":"127.0.0.1","description":"Lokaler Test","direction":"upload"}]}`, uploadRoot, port))
	request := httptest.NewRequest(http.MethodPut, "/api/config", body)
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	runtime := tftpServer.RuntimeConfig()
	if runtime.MaxTransfers != 75 || runtime.Timeout != 4*time.Second || runtime.Retries != 6 || runtime.GlobalRateLimit != 12<<20 || runtime.ConnectionRateLimit != 3<<20 || !runtime.UploadsEnabled {
		t.Fatalf("unexpected runtime config: %+v", runtime)
	}
	if runtime.AccessDefault != "deny" || len(runtime.AccessRules) != 1 || runtime.AccessRules[0].Network != "127.0.0.1/32" || runtime.AccessRules[0].Direction != "upload" {
		t.Fatalf("unexpected access policy: %+v", runtime)
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"maxTransfers": 75`)) {
		t.Fatalf("configuration was not persisted: %s", data)
	}
	if api.currentWebProtocol() != "https" || !bytes.Contains(data, []byte(`"webProtocol": "https"`)) {
		t.Fatalf("web protocol setting was not applied: %s", data)
	}
	if !bytes.Contains(data, []byte(`"accessDefault": "deny"`)) || !bytes.Contains(data, []byte(`"network": "127.0.0.1/32"`)) {
		t.Fatalf("access policy was not persisted: %s", data)
	}
	if !sameStoragePath(tftpServer.UploadRoot(), uploadRoot) || !bytes.Contains(data, []byte(`"uploadsEnabled": true`)) || !bytes.Contains(data, []byte(`"direction": "upload"`)) {
		t.Fatalf("upload configuration was not applied: root=%q config=%s", tftpServer.UploadRoot(), data)
	}
}

func TestNormalizeWebProtocol(t *testing.T) {
	for input, expected := range map[string]string{"": "http", " HTTP ": "http", "HTTPS": "https"} {
		actual, err := normalizeWebProtocol(input)
		if err != nil || actual != expected {
			t.Fatalf("normalizeWebProtocol(%q) = %q, %v; want %q", input, actual, err, expected)
		}
	}
	if _, err := normalizeWebProtocol("ftp"); err == nil {
		t.Fatal("expected unsupported web protocol to be rejected")
	}
}

func TestConfigurationChangesStoragePathWithoutMovingFiles(t *testing.T) {
	api, tftpServer := newTestAPI(t)
	oldRoot := tftpServer.Root()
	newRoot := filepath.Join(t.TempDir(), "new-storage")
	api.SetConfigPath(filepath.Join(t.TempDir(), "config", "helenatrix.json"))
	body := strings.NewReader(fmt.Sprintf(`{"storagePath":%q,"moveFiles":false,"listenAddress":"127.0.0.1","port":%d,"maxTransfers":20,"timeoutSeconds":3,"retries":5}`, newRoot, availableUDPPort(t)))
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/api/config", body))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if !sameStoragePath(tftpServer.Root(), newRoot) {
		t.Fatalf("root=%q, want %q", tftpServer.Root(), newRoot)
	}
	if _, err := os.Stat(filepath.Join(oldRoot, "image.bin")); err != nil {
		t.Fatalf("old file was unexpectedly changed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(newRoot, "image.bin")); !os.IsNotExist(err) {
		t.Fatalf("file was unexpectedly copied: %v", err)
	}
}

func TestConfigurationMovesStorageFilesAndRemovesOldPath(t *testing.T) {
	api, tftpServer := newTestAPI(t)
	oldRoot := tftpServer.Root()
	if err := os.MkdirAll(filepath.Join(oldRoot, "firmware"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldRoot, "firmware", "device.bin"), []byte("payload"), 0o640); err != nil {
		t.Fatal(err)
	}
	newRoot := filepath.Join(t.TempDir(), "migrated-storage")
	configPath := filepath.Join(t.TempDir(), "config", "helenatrix.json")
	api.SetConfigPath(configPath)
	body := strings.NewReader(fmt.Sprintf(`{"storagePath":%q,"moveFiles":true,"listenAddress":"127.0.0.1","port":%d,"maxTransfers":20,"timeoutSeconds":3,"retries":5}`, newRoot, availableUDPPort(t)))
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/api/config", body))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	content, err := os.ReadFile(filepath.Join(newRoot, "firmware", "device.bin"))
	if err != nil || string(content) != "payload" {
		t.Fatalf("migrated file=%q, %v", content, err)
	}
	if _, err := os.Stat(filepath.Join(newRoot, "image.bin")); err != nil {
		t.Fatalf("top-level file was not migrated: %v", err)
	}
	if _, err := os.Stat(oldRoot); !os.IsNotExist(err) {
		t.Fatalf("old storage path still exists or returned unexpected error: %v", err)
	}
	persisted, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(persisted, []byte(`"moveFiles"`)) || !bytes.Contains(persisted, []byte(`"storagePath"`)) {
		t.Fatalf("unexpected persisted configuration: %s", persisted)
	}
}

func TestStorageMigrationRejectsNonEmptyDestination(t *testing.T) {
	api, tftpServer := newTestAPI(t)
	newRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(newRoot, "existing.bin"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	body := strings.NewReader(fmt.Sprintf(`{"storagePath":%q,"moveFiles":true,"listenAddress":"127.0.0.1","port":%d,"maxTransfers":20,"timeoutSeconds":3,"retries":5}`, newRoot, availableUDPPort(t)))
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/api/config", body))
	if response.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if _, err := os.Stat(filepath.Join(tftpServer.Root(), "image.bin")); err != nil {
		t.Fatalf("source was changed after rejected migration: %v", err)
	}
}

func availableUDPPort(t *testing.T) int {
	t.Helper()
	listener, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	port := listener.LocalAddr().(*net.UDPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

func TestRestartEndpointRejectsStoppedListener(t *testing.T) {
	api, _ := newTestAPI(t)
	request := httptest.NewRequest(http.MethodPost, "/api/restart", nil)
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestFilesEndpoint(t *testing.T) {
	api, _ := newTestAPI(t)
	request := httptest.NewRequest(http.MethodGet, "/api/files", nil)
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"path":"image.bin"`) {
		t.Fatalf("unexpected response: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestEventsEndpointStartsSSEStream(t *testing.T) {
	api, _ := newTestAPI(t)
	server := httptest.NewServer(api.Handler())
	defer server.Close()
	client := &http.Client{Timeout: time.Second}
	response, err := client.Get(server.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("content type = %q", response.Header.Get("Content-Type"))
	}
	line, err := bufio.NewReader(response.Body).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if line != ": connected\n" {
		t.Fatalf("first SSE line = %q", line)
	}
}

func TestLocalCORS(t *testing.T) {
	api, _ := newTestAPI(t)
	for _, test := range []struct {
		origin  string
		allowed bool
	}{
		{"http://localhost", true},
		{"http://127.0.0.1:8080", true},
		{"https://example.com", false},
	} {
		request := httptest.NewRequest(http.MethodGet, "/api/status", nil)
		request.Header.Set("Origin", test.origin)
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, request)
		got := response.Header().Get("Access-Control-Allow-Origin")
		if test.allowed && got != test.origin {
			t.Fatalf("origin %q was not allowed", test.origin)
		}
		if !test.allowed && got != "" {
			t.Fatalf("origin %q was unexpectedly allowed", test.origin)
		}
	}
}

func TestUploadFile(t *testing.T) {
	api, tftpServer := newTestAPI(t)
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", "firmware.bin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("firmware-content")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/files", body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	content, err := os.ReadFile(filepath.Join(tftpServer.Root(), "firmware.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "firmware-content" {
		t.Fatalf("unexpected content %q", content)
	}

	body.Reset()
	writer = multipart.NewWriter(body)
	part, _ = writer.CreateFormFile("file", "firmware.bin")
	_, _ = part.Write([]byte("replacement"))
	_ = writer.Close()
	request = httptest.NewRequest(http.MethodPost, "/api/files", body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response = httptest.NewRecorder()
	api.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusConflict {
		t.Fatalf("duplicate status=%d, want %d", response.Code, http.StatusConflict)
	}
}

func TestSafeUploadName(t *testing.T) {
	for _, value := range []string{"firmware.bin", "../firmware.bin", `C:\\fakepath\\firmware.bin`} {
		name, err := safeUploadName(value)
		if err != nil || name != "firmware.bin" {
			t.Fatalf("safeUploadName(%q) = %q, %v", value, name, err)
		}
	}
	for _, value := range []string{"", ".", "..", ".upload-secret"} {
		if _, err := safeUploadName(value); err == nil {
			t.Fatalf("expected %q to be rejected", value)
		}
	}
}

func TestDownloadRenameAndDeleteFile(t *testing.T) {
	api, tftpServer := newTestAPI(t)
	handler := api.Handler()

	download := httptest.NewRecorder()
	handler.ServeHTTP(download, httptest.NewRequest(http.MethodGet, "/api/files/download?path=image.bin", nil))
	if download.Code != http.StatusOK || download.Body.String() != "test" {
		t.Fatalf("download status=%d body=%q", download.Code, download.Body.String())
	}
	if !strings.Contains(download.Header().Get("Content-Disposition"), "image.bin") {
		t.Fatalf("missing content disposition: %q", download.Header().Get("Content-Disposition"))
	}

	renameBody := strings.NewReader(`{"path":"image.bin","newName":"renamed.bin"}`)
	rename := httptest.NewRecorder()
	handler.ServeHTTP(rename, httptest.NewRequest(http.MethodPatch, "/api/files", renameBody))
	if rename.Code != http.StatusOK {
		t.Fatalf("rename status=%d body=%s", rename.Code, rename.Body.String())
	}
	if _, err := os.Stat(filepath.Join(tftpServer.Root(), "renamed.bin")); err != nil {
		t.Fatal(err)
	}

	deleteResponse := httptest.NewRecorder()
	handler.ServeHTTP(deleteResponse, httptest.NewRequest(http.MethodDelete, "/api/files?path=renamed.bin", nil))
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", deleteResponse.Code, deleteResponse.Body.String())
	}
	if _, err := os.Stat(filepath.Join(tftpServer.Root(), "renamed.bin")); !os.IsNotExist(err) {
		t.Fatalf("file still exists or unexpected error: %v", err)
	}
}

func TestFileActionsRejectPathTraversal(t *testing.T) {
	api, _ := newTestAPI(t)
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		path := "/api/files?path=../secret.txt"
		if method == http.MethodGet {
			path = "/api/files/download?path=../secret.txt"
		}
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, httptest.NewRequest(method, path, nil))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("%s traversal status=%d", method, response.Code)
		}
	}
}
