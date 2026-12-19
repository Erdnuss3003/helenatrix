package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"helenatrix/internal/sftpbackup"
)

type sftpHostKeyDiscoveryRequest struct {
	Host           string `json:"host"`
	Port           int    `json:"port"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

func (s *Server) sftpKeyPath() string { return filepath.Join(filepath.Dir(s.configPath), "sftp-key") }

func (s *Server) currentSFTPConfig() (sftpbackup.Config, error) {
	configuration, err := s.currentConfiguration()
	if err != nil {
		return sftpbackup.Config{}, err
	}
	if !configuration.SFTPEnabled {
		return sftpbackup.Config{}, errors.New("SFTP backup target is disabled")
	}
	config := sftpbackup.Config{Host: configuration.SFTPHost, Port: configuration.SFTPPort, Username: configuration.SFTPUsername, RemotePath: configuration.SFTPRemotePath, HostKeySHA256: configuration.SFTPHostKeySHA256, PrivateKeyPath: s.sftpKeyPath(), Timeout: time.Duration(configuration.SFTPTimeoutSeconds) * time.Second}
	if err := config.Normalize(); err != nil {
		return sftpbackup.Config{}, err
	}
	return config, nil
}

func (s *Server) uploadSFTPKey(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, 64<<10)
	data, err := io.ReadAll(request.Body)
	if err != nil || len(data) == 0 {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid SFTP private key"})
		return
	}
	keyPath := s.sftpKeyPath()
	if err := os.MkdirAll(filepath.Dir(keyPath), 0o750); err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not store SFTP private key"})
		return
	}
	temporary := keyPath + ".tmp"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not store SFTP private key"})
		return
	}
	if err := sftpbackup.ValidatePrivateKey(temporary); err != nil {
		_ = os.Remove(temporary)
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	previous := keyPath + ".previous"
	_ = os.Remove(previous)
	if _, err := os.Stat(keyPath); err == nil {
		if err := os.Rename(keyPath, previous); err != nil {
			_ = os.Remove(temporary)
			writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not replace SFTP private key"})
			return
		}
	}
	if err := os.Rename(temporary, keyPath); err != nil {
		_ = os.Rename(previous, keyPath)
		_ = os.Remove(temporary)
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not store SFTP private key"})
		return
	}
	if err := protectSFTPKey(keyPath); err != nil {
		_ = os.Remove(keyPath)
		_ = os.Rename(previous, keyPath)
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not protect SFTP private key"})
		return
	}
	_ = os.Remove(previous)
	writeJSON(writer, http.StatusOK, map[string]bool{"keyConfigured": true})
}

func (s *Server) testSFTP(writer http.ResponseWriter, _ *http.Request) {
	config, err := s.currentSFTPConfig()
	if err == nil {
		err = sftpbackup.Test(config)
	}
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]bool{"connected": true})
}

func (s *Server) discoverSFTPHostKey(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, 8<<10)
	var payload sftpHostKeyDiscoveryRequest
	if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid SFTP host key discovery request"})
		return
	}
	fingerprint, algorithm, err := sftpbackup.DiscoverHostKey(payload.Host, payload.Port, time.Duration(payload.TimeoutSeconds)*time.Second)
	if err != nil {
		writeJSON(writer, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"fingerprint": fingerprint, "algorithm": algorithm, "trusted": false})
}

func (s *Server) uploadBackupToSFTP(writer http.ResponseWriter, request *http.Request) {
	name := request.URL.Query().Get("name")
	localPath, ok := s.safeBackupPath(name)
	if !ok {
		writeJSON(writer, http.StatusNotFound, map[string]string{"error": "backup not found"})
		return
	}
	config, err := s.currentSFTPConfig()
	if err == nil {
		err = sftpbackup.Upload(config, localPath)
	}
	if err != nil {
		writeJSON(writer, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"uploaded": true, "name": name})
}
