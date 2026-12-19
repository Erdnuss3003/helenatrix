package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var backupNamePattern = regexp.MustCompile(`^(?:helenatrix|tftp-helenatrix)-[0-9]{8}-[0-9]{6}\.tar\.gz(?:\.enc)?$`)

type BackupArchive struct {
	Name       string    `json:"name"`
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modifiedAt"`
	Encrypted  bool      `json:"encrypted"`
}

type BackupOperation struct {
	ID          string    `json:"id"`
	Action      string    `json:"action"`
	Name        string    `json:"name,omitempty"`
	Status      string    `json:"status"`
	RequestedAt time.Time `json:"requestedAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Message     string    `json:"message,omitempty"`
}

func (s *Server) backupOperationPath() string {
	if strings.TrimSpace(s.configPath) == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(s.configPath), "backup-operation.json")
}

func (s *Server) readBackupOperation() (BackupOperation, error) {
	path := s.backupOperationPath()
	if path == "" {
		return BackupOperation{}, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return BackupOperation{}, nil
	}
	if err != nil {
		return BackupOperation{}, err
	}
	var operation BackupOperation
	if err := json.Unmarshal(data, &operation); err != nil {
		return BackupOperation{}, err
	}
	return operation, nil
}

func (s *Server) writeBackupOperation(operation BackupOperation) error {
	path := s.backupOperationPath()
	if path == "" {
		return errors.New("backup operation path is not configured")
	}
	data, err := json.MarshalIndent(operation, "", "  ")
	if err != nil {
		return err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, append(data, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(temporary, path); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return nil
}

func (s *Server) backupArchives() ([]BackupArchive, error) {
	backupDir, err := s.currentBackupDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(backupDir)
	if errors.Is(err, os.ErrNotExist) {
		return []BackupArchive{}, nil
	}
	if err != nil {
		return nil, err
	}
	archives := make([]BackupArchive, 0)
	for _, entry := range entries {
		if entry.Type().IsRegular() && backupNamePattern.MatchString(entry.Name()) {
			info, err := entry.Info()
			if err != nil {
				return nil, err
			}
			archives = append(archives, BackupArchive{Name: entry.Name(), Size: info.Size(), ModifiedAt: info.ModTime().UTC(), Encrypted: strings.HasSuffix(entry.Name(), ".enc")})
		}
	}
	sort.Slice(archives, func(i, j int) bool { return archives[i].ModifiedAt.After(archives[j].ModifiedAt) })
	return archives, nil
}

func (s *Server) currentBackupDir() (string, error) {
	configuration, err := LoadBackupAutomation(s.configPath)
	if err != nil {
		return "", err
	}
	base, err := filepath.Abs(s.backupDir)
	if err != nil {
		return "", err
	}
	selected := filepath.Join(base, filepath.FromSlash(configuration.BackupDirectory))
	if selected != base && !strings.HasPrefix(selected, base+string(filepath.Separator)) {
		return "", errors.New("backup directory escapes backup volume")
	}
	relative, err := filepath.Rel(base, selected)
	if err != nil {
		return "", fmt.Errorf("resolve backup directory: %w", err)
	}
	current := base
	for _, component := range strings.Split(relative, string(filepath.Separator)) {
		if component == "" || component == "." {
			continue
		}
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if err != nil {
			return "", fmt.Errorf("inspect backup directory: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("backup directory contains a symbolic link")
		}
	}
	return selected, nil
}

func (s *Server) listBackups(writer http.ResponseWriter, _ *http.Request) {
	archives, err := s.backupArchives()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not list appliance backups"})
		return
	}
	s.operationMu.RLock()
	operation, operationErr := s.readBackupOperation()
	s.operationMu.RUnlock()
	if operationErr != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not read backup operation"})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"backups": archives, "operation": operation})
}

func (s *Server) safeBackupPath(name string) (string, bool) {
	if !backupNamePattern.MatchString(name) {
		return "", false
	}
	backupDir, err := s.currentBackupDir()
	if err != nil {
		return "", false
	}
	path := filepath.Join(backupDir, name)
	info, err := os.Lstat(path)
	return path, err == nil && info.Mode().IsRegular()
}

func (s *Server) downloadBackup(writer http.ResponseWriter, request *http.Request) {
	name := request.URL.Query().Get("name")
	path, ok := s.safeBackupPath(name)
	if !ok {
		writeJSON(writer, http.StatusNotFound, map[string]string{"error": "backup not found"})
		return
	}
	file, err := os.Open(path)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not open backup"})
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not inspect backup"})
		return
	}
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	writer.Header().Set("Content-Type", "application/octet-stream")
	writer.Header().Set("Content-Disposition", disposition)
	writer.Header().Set("Content-Length", fmt.Sprintf("%d", info.Size()))
	writer.Header().Set("Cache-Control", "no-store")
	_, _ = io.Copy(writer, file)
}

func newOperationID() (string, error) {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return hex.EncodeToString(data), nil
}

func (s *Server) requestBackupAction(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, 16<<10)
	var input struct {
		Action string `json:"action"`
		Name   string `json:"name"`
	}
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || (input.Action != "create" && input.Action != "verify" && input.Action != "restore") {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid backup action"})
		return
	}
	if input.Action != "create" {
		if _, ok := s.safeBackupPath(input.Name); !ok {
			writeJSON(writer, http.StatusNotFound, map[string]string{"error": "backup not found"})
			return
		}
	} else {
		input.Name = ""
	}
	s.operationMu.Lock()
	defer s.operationMu.Unlock()
	current, err := s.readBackupOperation()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not read backup operation"})
		return
	}
	if current.Status == "pending" || current.Status == "running" {
		writeJSON(writer, http.StatusConflict, map[string]string{"error": "another backup operation is already active"})
		return
	}
	id, err := newOperationID()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not create backup operation"})
		return
	}
	now := time.Now().UTC()
	operation := BackupOperation{ID: id, Action: input.Action, Name: input.Name, Status: "pending", RequestedAt: now, UpdatedAt: now}
	if err := s.writeBackupOperation(operation); err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not persist backup operation"})
		return
	}
	writeJSON(writer, http.StatusAccepted, operation)
}

func (s *Server) getBackupOperation(writer http.ResponseWriter, request *http.Request) {
	s.operationMu.RLock()
	operation, err := s.readBackupOperation()
	s.operationMu.RUnlock()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not read backup operation"})
		return
	}
	if request.URL.Query().Get("format") == "scheduler" {
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(writer, "id=%s\naction=%s\nname=%s\nstatus=%s\n", operation.ID, operation.Action, operation.Name, operation.Status)
		return
	}
	writeJSON(writer, http.StatusOK, operation)
}

func (s *Server) updateBackupOperation(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, 32<<10)
	if err := request.ParseForm(); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid backup operation"})
		return
	}
	id, action, name, status := request.FormValue("id"), request.FormValue("action"), request.FormValue("name"), request.FormValue("status")
	if len(id) != 32 || (action != "create" && action != "verify" && action != "restore") || (status != "running" && status != "success" && status != "failed") {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid backup operation update"})
		return
	}
	if name != "" && !backupNamePattern.MatchString(name) {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid backup name"})
		return
	}
	message := strings.TrimSpace(strings.NewReplacer("\x00", "", "\r", " ").Replace(request.FormValue("message")))
	if len(message) > 4000 {
		message = message[len(message)-4000:]
	}
	s.operationMu.Lock()
	operation := BackupOperation{ID: id, Action: action, Name: name, Status: status, UpdatedAt: time.Now().UTC(), Message: message}
	current, _ := s.readBackupOperation()
	if current.ID == id {
		operation.RequestedAt = current.RequestedAt
	} else {
		operation.RequestedAt = operation.UpdatedAt
	}
	err := s.writeBackupOperation(operation)
	s.operationMu.Unlock()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not persist backup operation"})
		return
	}
	if status == "failed" && s.syslog != nil {
		_ = s.syslog.Warning(fmt.Sprintf("backup operation %s failed: %s", action, message))
	}
	writeJSON(writer, http.StatusOK, operation)
}
