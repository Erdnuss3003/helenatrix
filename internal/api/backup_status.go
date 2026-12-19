package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type BackupTaskStatus struct {
	Status    string    `json:"status"`
	Timestamp time.Time `json:"timestamp"`
	Message   string    `json:"message"`
}

type BackupStatus struct {
	Backup    BackupTaskStatus `json:"backup"`
	Rehearsal BackupTaskStatus `json:"rehearsal"`
}

func (s *Server) backupStatusPath() string {
	if strings.TrimSpace(s.configPath) == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(s.configPath), "backup-status.json")
}

func (s *Server) readBackupStatus() (BackupStatus, error) {
	path := s.backupStatusPath()
	if path == "" {
		return BackupStatus{}, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return BackupStatus{}, nil
	}
	if err != nil {
		return BackupStatus{}, fmt.Errorf("read backup status: %w", err)
	}
	var status BackupStatus
	if err := json.Unmarshal(data, &status); err != nil {
		return BackupStatus{}, fmt.Errorf("decode backup status: %w", err)
	}
	return status, nil
}

func (s *Server) writeBackupStatus(status BackupStatus) error {
	path := s.backupStatusPath()
	if path == "" {
		return errors.New("backup status path is not configured")
	}
	data, err := json.MarshalIndent(status, "", "  ")
	if err != nil {
		return fmt.Errorf("encode backup status: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create backup status directory: %w", err)
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write backup status: %w", err)
	}
	if err := os.Rename(temporary, path); err != nil {
		_ = os.Remove(temporary)
		return fmt.Errorf("replace backup status: %w", err)
	}
	return nil
}

func (s *Server) getBackupStatus(writer http.ResponseWriter, _ *http.Request) {
	s.backupMu.RLock()
	defer s.backupMu.RUnlock()
	status, err := s.readBackupStatus()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not read backup status"})
		return
	}
	writeJSON(writer, http.StatusOK, status)
}

func (s *Server) updateBackupStatus(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, 16<<10)
	if err := request.ParseForm(); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid backup status"})
		return
	}
	kind := request.FormValue("kind")
	state := request.FormValue("status")
	if kind != "backup" && kind != "rehearsal" {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid backup task kind"})
		return
	}
	if state != "success" && state != "failed" {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid backup task status"})
		return
	}
	timestamp, err := time.Parse(time.RFC3339, request.FormValue("timestamp"))
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid backup task timestamp"})
		return
	}
	message := strings.TrimSpace(strings.NewReplacer("\x00", "", "\r", " ").Replace(request.FormValue("message")))
	if len(message) > 2000 {
		message = message[:2000]
	}
	task := BackupTaskStatus{Status: state, Timestamp: timestamp.UTC(), Message: message}

	s.backupMu.Lock()
	status, err := s.readBackupStatus()
	if err == nil {
		if kind == "backup" {
			status.Backup = task
		} else {
			status.Rehearsal = task
		}
		err = s.writeBackupStatus(status)
	}
	s.backupMu.Unlock()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not persist backup status"})
		return
	}
	if state == "failed" && s.syslog != nil {
		_ = s.syslog.Warning(fmt.Sprintf("backup.%s failed: %s", kind, message))
	}
	writeJSON(writer, http.StatusOK, status)
}
