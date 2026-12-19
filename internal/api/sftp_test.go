package api

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"helenatrix/internal/ftpserver"
	managedsftp "helenatrix/internal/sftpserver"
)

func TestSFTPConfigurationPersistsAndProtectsHostKeyPath(t *testing.T) {
	directory := t.TempDir()
	users, err := ftpserver.LoadUserStore(filepath.Join(directory, "users.json"))
	if err != nil {
		t.Fatal(err)
	}
	hostKey := filepath.Join(directory, "host-key")
	service, err := managedsftp.New(managedsftp.Config{ListenAddress: "127.0.0.1", Port: 2222, HostKeyPath: hostKey, MaxConnections: 10, IdleSeconds: 60}, users, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	api, _ := testFTPAPI(t)
	configPath := filepath.Join(directory, "sftp.json")
	api.SetSFTP(service, configPath)
	payload := `{"enabled":false,"listenAddress":"127.0.0.1","port":2223,"hostKeyPath":"/untrusted/path","maxConnections":20,"idleSeconds":120}`
	request := httptest.NewRequest(http.MethodPut, "/api/sftp/config", strings.NewReader(payload))
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var config managedsftp.Config
	if err := json.Unmarshal(response.Body.Bytes(), &config); err != nil {
		t.Fatal(err)
	}
	if config.Port != 2223 || config.HostKeyPath != hostKey {
		t.Fatalf("unexpected config: %+v", config)
	}
	persisted, err := managedsftp.LoadConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if persisted.Port != 2223 || persisted.HostKeyPath != hostKey {
		t.Fatalf("unexpected persisted config: %+v", persisted)
	}
}
