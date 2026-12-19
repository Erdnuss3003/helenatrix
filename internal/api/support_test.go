package api

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"helenatrix/internal/auditlog"
)

func TestSupportBundleRedactsSecrets(t *testing.T) {
	api, tftpServer := newTestAPI(t)
	api.configPath = filepath.Join(t.TempDir(), "helenatrix.json")
	privateKeyFixture := "-----BEGIN PRIVATE" + " KEY----- private-key-must-not-leak -----END PRIVATE" + " KEY-----"
	configuration := fmt.Sprintf(`{"syslogAddress":"logs.example","sftpUsername":"backup-user","sftpSecret":"must-not-leak","apiKey":"api-key-must-not-leak","endpoint":"https://admin:url-password@backup.example/path","certificate":%q}`, privateKeyFixture)
	if err := os.WriteFile(api.configPath, []byte(configuration), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tftpServer.Root(), "customer-contract-secret.txt"), []byte("customer-file-content-must-not-leak"), 0o600); err != nil {
		t.Fatal(err)
	}
	audit, err := auditlog.Open(filepath.Join(t.TempDir(), "audit.jsonl"), 100)
	if err != nil {
		t.Fatal(err)
	}
	if err = audit.Append(auditlog.Entry{CreatedAt: time.Now(), Action: "file.download", Target: "customer-contract-secret.txt", Details: map[string]any{"authorization": "Bearer audit-token-must-not-leak"}}); err != nil {
		t.Fatal(err)
	}
	api.SetAuditLog(audit)
	preview := httptest.NewRecorder()
	api.Handler().ServeHTTP(preview, httptest.NewRequest(http.MethodGet, "/api/support/preview", nil))
	if preview.Code != http.StatusOK || !strings.Contains(preview.Body.String(), "supportCaseId") {
		t.Fatalf("preview: %d %s", preview.Code, preview.Body.String())
	}
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/support/bundle?case=HTX-TEST", nil))
	zr, err := gzip.NewReader(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	all := ""
	files := map[string]bool{}
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if header.Mode != 0o600 || filepath.IsAbs(header.Name) || strings.Contains(header.Name, "..") {
			t.Fatalf("unsafe support bundle entry: %+v", header)
		}
		files[header.Name] = true
		value, _ := io.ReadAll(tr)
		all += string(value)
	}
	for _, forbidden := range []string{"must-not-leak", "customer-contract-secret.txt", "customer-file-content", "url-password"} {
		if strings.Contains(all, forbidden) {
			t.Fatalf("support bundle leaked protected value %q", forbidden)
		}
	}
	for _, required := range []string{"system-summary.json", "configuration-redacted.json", "audit-recent-redacted.json"} {
		if !files[required] {
			t.Fatalf("support bundle is missing %s", required)
		}
	}
	if !strings.Contains(all, "[REDACTED]") || !strings.Contains(all, "file.download") {
		t.Fatal("support bundle lost useful audit evidence or did not mark redactions")
	}
	var result map[string]any
	if err := json.Unmarshal([]byte(preview.Body.String()), &result); err != nil {
		t.Fatal(err)
	}
}
