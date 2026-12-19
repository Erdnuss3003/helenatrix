package api

import (
	"encoding/json"
	"net/http"

	managedsftp "helenatrix/internal/sftpserver"
)

func (s *Server) sftpAvailable(w http.ResponseWriter) bool {
	if s.sftp == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "SFTP service is unavailable"})
		return false
	}
	return true
}
func (s *Server) sftpStatus(w http.ResponseWriter, _ *http.Request) {
	if s.sftpAvailable(w) {
		writeJSON(w, http.StatusOK, s.sftp.Status())
	}
}
func (s *Server) getSFTPConfiguration(w http.ResponseWriter, _ *http.Request) {
	if s.sftpAvailable(w) {
		writeJSON(w, http.StatusOK, s.sftp.Config())
	}
}
func (s *Server) updateSFTPConfiguration(w http.ResponseWriter, r *http.Request) {
	if !s.sftpAvailable(w) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	var config managedsftp.Config
	if err := d.Decode(&config); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid SFTP configuration payload"})
		return
	}
	previous := s.sftp.Config()
	config.HostKeyPath = previous.HostKeyPath
	if err := s.sftp.ApplyConfig(config); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if err := managedsftp.SaveConfig(s.sftpConfigPath, s.sftp.Config()); err != nil {
		_ = s.sftp.ApplyConfig(previous)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not persist SFTP configuration"})
		return
	}
	s.logger.Printf("SFTP configuration updated enabled=%t address=%s", config.Enabled, config.Address())
	writeJSON(w, http.StatusOK, s.sftp.Config())
}
func (s *Server) setSFTPEnabled(w http.ResponseWriter, enabled bool) {
	if !s.sftpAvailable(w) {
		return
	}
	previous := s.sftp.Config()
	config := previous
	config.Enabled = enabled
	if err := s.sftp.ApplyConfig(config); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if err := managedsftp.SaveConfig(s.sftpConfigPath, s.sftp.Config()); err != nil {
		_ = s.sftp.ApplyConfig(previous)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "SFTP state could not be persisted"})
		return
	}
	writeJSON(w, http.StatusOK, s.sftp.Status())
}
func (s *Server) startSFTP(w http.ResponseWriter, _ *http.Request) { s.setSFTPEnabled(w, true) }
func (s *Server) stopSFTP(w http.ResponseWriter, _ *http.Request)  { s.setSFTPEnabled(w, false) }
func (s *Server) restartSFTP(w http.ResponseWriter, _ *http.Request) {
	if !s.sftpAvailable(w) {
		return
	}
	config := s.sftp.Config()
	if !config.Enabled {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "SFTP service is disabled"})
		return
	}
	if err := s.sftp.ApplyConfig(config); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, s.sftp.Status())
}
