package api

import (
	"archive/tar"
	"compress/gzip"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"sort"
	"strings"
	"time"

	"helenatrix/internal/auditlog"
)

type supportPreview struct {
	SupportCaseID string   `json:"supportCaseId"`
	CreatedAt     string   `json:"createdAt"`
	Files         []string `json:"files"`
	Redaction     string   `json:"redaction"`
}

func newSupportCaseID() string {
	value := make([]byte, 6)
	if _, err := rand.Read(value); err != nil {
		return "HTX-" + time.Now().UTC().Format("20060102-150405")
	}
	return "HTX-" + time.Now().UTC().Format("20060102") + "-" + strings.ToUpper(hex.EncodeToString(value))
}

func (s *Server) supportData(caseID string) map[string][]byte {
	now := time.Now().UTC()
	active, completed, failed := s.tftp.TransferCounts()
	summary := map[string]any{
		"supportCaseId": caseID, "createdAt": now.Format(time.RFC3339),
		"runtime":  map[string]any{"goVersion": runtime.Version(), "os": runtime.GOOS, "architecture": runtime.GOARCH, "cpuCount": runtime.NumCPU()},
		"services": map[string]any{"tftp": s.tftp.Status(), "transfers": map[string]int{"active": active, "completed": completed, "failed": failed}},
	}
	if s.ftp != nil {
		summary["services"].(map[string]any)["ftp"] = s.ftp.Status()
	}
	if s.sftp != nil {
		summary["services"].(map[string]any)["sftp"] = s.sftp.Status()
	}
	data := map[string][]byte{"system-summary.json": prettyJSON(summary)}
	if rawConfiguration, err := os.ReadFile(s.configPath); err == nil && len(rawConfiguration) <= 1024*1024 {
		var configuration any
		if json.Unmarshal(rawConfiguration, &configuration) == nil {
			data["configuration-redacted.json"] = prettyJSON(redactSupportNode(configuration))
		}
	}
	if s.storages != nil {
		defaultAction, storages, rules := s.storages.Snapshot()
		data["storage-policy.json"] = prettyJSON(redactSupportValue(map[string]any{"defaultAction": defaultAction, "storages": storages, "rules": rules}))
	}
	if s.audit != nil {
		data["audit-recent-redacted.json"] = prettyJSON(redactSupportAudit(s.audit.Recent(250)))
	}
	for _, source := range []struct{ name, path string }{{"container-process-status.txt", "/proc/1/status"}, {"operating-system.txt", "/etc/os-release"}} {
		if value, err := os.ReadFile(source.path); err == nil && len(value) <= 256*1024 {
			data[source.name] = value
		}
	}
	return data
}

func prettyJSON(value any) []byte {
	result, _ := json.MarshalIndent(value, "", "  ")
	return append(result, '\n')
}

func redactSupportValue(value any) any {
	encoded, _ := json.Marshal(value)
	var generic any
	if json.Unmarshal(encoded, &generic) != nil {
		return map[string]string{"redaction": "unavailable"}
	}
	return redactSupportNode(generic)
}

func redactSupportNode(value any) any {
	switch item := value.(type) {
	case map[string]any:
		for key, child := range item {
			lower := strings.ToLower(key)
			if supportSensitiveKey(lower) {
				item[key] = "[REDACTED]"
			} else {
				item[key] = redactSupportNode(child)
			}
		}
	case []any:
		for index := range item {
			item[index] = redactSupportNode(item[index])
		}
	case string:
		return redactSupportString(item)
	}
	return value
}

func supportSensitiveKey(lower string) bool {
	for _, marker := range []string{"password", "passphrase", "secret", "token", "credential", "authorization", "privatekey", "private_key", "apikey", "api_key", "clientsecret", "client_secret", "signature"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func redactSupportString(value string) string {
	lower := strings.ToLower(strings.TrimSpace(value))
	if strings.Contains(lower, "-----begin ") && strings.Contains(lower, "private key-----") {
		return "[REDACTED]"
	}
	if strings.HasPrefix(lower, "bearer ") || strings.HasPrefix(lower, "basic ") {
		return "[REDACTED]"
	}
	if parsed, err := url.Parse(value); err == nil && parsed.User != nil {
		parsed.User = url.User("[REDACTED]")
		return parsed.String()
	}
	return value
}

func redactSupportAudit(entries []auditlog.Entry) any {
	redacted := redactSupportValue(entries)
	items, ok := redacted.([]any)
	if !ok {
		return redacted
	}
	for _, value := range items {
		if entry, ok := value.(map[string]any); ok {
			// Audit targets can contain customer file names and paths. The action
			// remains useful for support without disclosing that customer data.
			if _, exists := entry["target"]; exists {
				entry["target"] = "[REDACTED]"
			}
		}
	}
	return items
}

func (s *Server) supportPreview(writer http.ResponseWriter, _ *http.Request) {
	caseID := newSupportCaseID()
	data := s.supportData(caseID)
	files := make([]string, 0, len(data))
	for name := range data {
		files = append(files, name)
	}
	sort.Strings(files)
	writeJSON(writer, http.StatusOK, supportPreview{SupportCaseID: caseID, CreatedAt: time.Now().UTC().Format(time.RFC3339), Files: files, Redaction: "Passwörter, Passphrasen, Tokens, Secrets, private Schlüssel und Signaturen werden automatisch entfernt."})
}

func (s *Server) supportBundle(writer http.ResponseWriter, request *http.Request) {
	caseID := strings.TrimSpace(request.URL.Query().Get("case"))
	if caseID == "" || len(caseID) > 64 || strings.ContainsAny(caseID, "\r\n/\\") {
		caseID = newSupportCaseID()
	}
	writer.Header().Set("Content-Type", "application/gzip")
	writer.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="helenatrix-support-%s.tar.gz"`, caseID))
	writer.Header().Set("Cache-Control", "no-store")
	gzipWriter := gzip.NewWriter(writer)
	tarWriter := tar.NewWriter(gzipWriter)
	now := time.Now().UTC()
	for name, content := range s.supportData(caseID) {
		_ = tarWriter.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(content)), ModTime: now})
		_, _ = tarWriter.Write(content)
	}
	_ = tarWriter.Close()
	_ = gzipWriter.Close()
}
