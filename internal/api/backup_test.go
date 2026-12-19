package api

import (
	"encoding/json"
	"fmt"
	installation "helenatrix/internal/installation"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConfigurationBackupExportAndImport(t *testing.T) {
	api, tftpServer := newTestAPI(t)
	api.SetConfigPath(t.TempDir() + "/helenatrix.json")

	exportResponse := httptest.NewRecorder()
	api.Handler().ServeHTTP(exportResponse, httptest.NewRequest(http.MethodGet, "/api/config/backup", nil))
	if exportResponse.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", exportResponse.Code, exportResponse.Body.String())
	}
	if contentType := exportResponse.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "application/yaml") {
		t.Fatalf("unexpected content type %q", contentType)
	}
	yamlBackup := exportResponse.Body.String()
	for _, expected := range []string{"format: helenatrix-configuration", "version: 1", "configuration:", "uploadPath:", "uploadsEnabled: false", "accessRules:"} {
		if !strings.Contains(yamlBackup, expected) {
			t.Fatalf("backup does not contain %q:\n%s", expected, yamlBackup)
		}
	}
	yamlBackup = strings.Replace(yamlBackup, "maxTransfers: 20", "maxTransfers: 37", 1)
	yamlBackup = strings.Replace(yamlBackup, "listenAddress: 0.0.0.0", "listenAddress: 127.0.0.1", 1)
	yamlBackup = strings.Replace(yamlBackup, "port: 69", fmt.Sprintf("port: %d", availableUDPPort(t)), 1)
	importResponse := httptest.NewRecorder()
	api.Handler().ServeHTTP(importResponse, httptest.NewRequest(http.MethodPost, "/api/config/restore", strings.NewReader(yamlBackup)))
	if importResponse.Code != http.StatusOK {
		t.Fatalf("import status=%d body=%s", importResponse.Code, importResponse.Body.String())
	}
	if actual := tftpServer.RuntimeConfig().MaxTransfers; actual != 37 {
		t.Fatalf("max transfers=%d, want 37", actual)
	}
}

func TestConfigurationBackupWithUsersCanBeInspected(t *testing.T) {
	api, _ := newTestAPI(t)
	api.SetConfigPath(t.TempDir() + "/helenatrix.json")
	payload := `{"interfaceLanguage":"en","users":[{"username":"admin","displayName":"Administrator","passwordHash":"$2y$10$example","systemRole":"system_admin","active":true}]}`
	exportResponse := httptest.NewRecorder()
	api.Handler().ServeHTTP(exportResponse, httptest.NewRequest(http.MethodPost, "/api/config/backup", strings.NewReader(payload)))
	if exportResponse.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", exportResponse.Code, exportResponse.Body.String())
	}
	yamlBackup := exportResponse.Body.String()
	for _, expected := range []string{"version: 2", "interfaceLanguage: en", "users:", "username: admin", `passwordHash: $2y$10$example`} {
		if !strings.Contains(yamlBackup, expected) {
			t.Fatalf("backup does not contain %q:\n%s", expected, yamlBackup)
		}
	}

	inspectResponse := httptest.NewRecorder()
	api.Handler().ServeHTTP(inspectResponse, httptest.NewRequest(http.MethodPost, "/api/config/inspect", strings.NewReader(yamlBackup)))
	if inspectResponse.Code != http.StatusOK {
		t.Fatalf("inspect status=%d body=%s", inspectResponse.Code, inspectResponse.Body.String())
	}
	var inspected configurationBackup
	if err := json.Unmarshal(inspectResponse.Body.Bytes(), &inspected); err != nil {
		t.Fatalf("decode inspection: %v", err)
	}
	if inspected.Version != userBackupVersion || inspected.InterfaceLanguage != "en" || len(inspected.Users) != 1 || inspected.Users[0].Username != "admin" {
		t.Fatalf("unexpected inspection: %#v", inspected)
	}
}

func TestConfigurationBackupCanIncludeInstallationIdentity(t *testing.T) {
	api, _ := newTestAPI(t)
	directory := t.TempDir()
	manager, err := installation.NewManager(directory + "/installation-id")
	if err != nil {
		t.Fatal(err)
	}
	api.SetIdentityManager(manager)
	payload := `{"interfaceLanguage":"de","users":[],"includeIdentity":true}`
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/config/backup", strings.NewReader(payload)))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	for _, expected := range []string{"version: 3", "identity:", "installationId:"} {
		if !strings.Contains(response.Body.String(), expected) {
			t.Fatalf("backup missing %q: %s", expected, response.Body.String())
		}
	}
}

func TestConfigurationBackupRejectsUnknownFieldsAndVersion(t *testing.T) {
	api, _ := newTestAPI(t)
	tests := []string{
		"format: helenatrix-configuration\nversion: 1\nunknown: true\nconfiguration: {}\n",
		"format: helenatrix-configuration\nversion: 99\nconfiguration: {}\n",
		"format: helenatrix-configuration\nversion: 1\nconfiguration: {}\nusers:\n  - username: admin\n",
		"format: helenatrix-configuration\nversion: 2\ninterfaceLanguage: fr\nconfiguration: {}\n",
	}
	for _, backup := range tests {
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/config/restore", strings.NewReader(backup)))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
		}
	}
}
