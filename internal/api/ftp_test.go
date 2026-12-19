package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	managedftp "helenatrix/internal/ftpserver"
)

func testFTPAPI(t *testing.T) (*Server, *managedftp.Server) {
	t.Helper()
	api, _ := newTestAPI(t)
	directory := t.TempDir()
	users, err := managedftp.LoadUserStore(filepath.Join(directory, "ftp-users.json"))
	if err != nil {
		t.Fatal(err)
	}
	config := managedftp.DefaultConfig()
	config.TLSMode = managedftp.TLSDisabled
	ftp, err := managedftp.New(config, users, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	api.SetFTP(ftp, users, filepath.Join(directory, "ftp.json"))
	return api, ftp
}

func TestFTPStatusIsIncludedInSystemStatus(t *testing.T) {
	api, _ := testFTPAPI(t)
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if _, ok := payload["ftp"]; !ok {
		t.Fatal("system status does not contain FTP status")
	}
}

func TestFTPUserAPIHashesPasswordAndNeverReturnsHash(t *testing.T) {
	api, _ := testFTPAPI(t)
	body, _ := json.Marshal(map[string]any{"username": "customer", "password": "a-secure-password", "root": filepath.Join(t.TempDir(), "home"), "canRead": true, "canWrite": false, "enabled": true})
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/ftp/users", bytes.NewReader(body)))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if bytes.Contains(response.Body.Bytes(), []byte("password")) || bytes.Contains(response.Body.Bytes(), []byte("$2")) {
		t.Fatalf("password material leaked in response: %s", response.Body.String())
	}
}

func TestFTPConfigurationUpdateIsPersisted(t *testing.T) {
	api, ftp := testFTPAPI(t)
	config := ftp.Config()
	config.MaxConnections = 37
	body, _ := json.Marshal(config)
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/api/ftp/config", bytes.NewReader(body)))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	loaded, err := managedftp.LoadConfig(api.ftpConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.MaxConnections != 37 {
		t.Fatalf("persisted maximum connections = %d", loaded.MaxConnections)
	}
}

func TestGenerateFTPCertificateEndpoint(t *testing.T) {
	api, _ := testFTPAPI(t)
	body := bytes.NewBufferString(`{"names":["localhost","127.0.0.1"],"validDays":30}`)
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/ftp/certificate/generate", body))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var info managedftp.CertificateInfo
	if err := json.Unmarshal(response.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if !info.Configured || !info.SelfSigned {
		t.Fatalf("unexpected certificate: %+v", info)
	}
	config := api.ftp.Config()
	if config.CertificatePath == "" || config.PrivateKeyPath == "" {
		t.Fatal("certificate paths were not stored")
	}
}
