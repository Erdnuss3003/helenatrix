package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	managedftp "helenatrix/internal/ftpserver"
)

func (s *Server) ftpAvailable(writer http.ResponseWriter) bool {
	if s.ftp == nil || s.ftpUsers == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]string{"error": "FTP service is unavailable"})
		return false
	}
	return true
}
func (s *Server) ftpStatus(writer http.ResponseWriter, _ *http.Request) {
	if !s.ftpAvailable(writer) {
		return
	}
	writeJSON(writer, http.StatusOK, s.ftp.Status())
}
func (s *Server) getFTPConfiguration(writer http.ResponseWriter, _ *http.Request) {
	if !s.ftpAvailable(writer) {
		return
	}
	writeJSON(writer, http.StatusOK, s.ftp.Config())
}
func (s *Server) updateFTPConfiguration(writer http.ResponseWriter, request *http.Request) {
	if !s.ftpAvailable(writer) {
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 32<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var config managedftp.Config
	if err := decoder.Decode(&config); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid FTP configuration payload"})
		return
	}
	previous := s.ftp.Config()
	if err := s.ftp.ApplyConfig(config); err != nil {
		writeJSON(writer, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if err := managedftp.SaveConfig(s.ftpConfigPath, config); err != nil {
		_ = s.ftp.ApplyConfig(previous)
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not persist FTP configuration"})
		return
	}
	s.logger.Printf("FTP configuration updated enabled=%t address=%s tls=%s", config.Enabled, config.Address(), config.TLSMode)
	writeJSON(writer, http.StatusOK, s.ftp.Config())
}
func (s *Server) listFTPUsers(writer http.ResponseWriter, _ *http.Request) {
	if !s.ftpAvailable(writer) {
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"users": s.ftpUsers.List()})
}
func (s *Server) upsertFTPUser(writer http.ResponseWriter, request *http.Request) {
	if !s.ftpAvailable(writer) {
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 16<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var payload struct {
		Username  string `json:"username"`
		Password  string `json:"password"`
		Root      string `json:"root"`
		StorageID string `json:"storageId"`
		CanRead   bool   `json:"canRead"`
		CanWrite  bool   `json:"canWrite"`
		Enabled   bool   `json:"enabled"`
	}
	if err := decoder.Decode(&payload); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid FTP user payload"})
		return
	}
	if payload.StorageID != "" && s.storages != nil {
		storage, ok := s.storages.Get(payload.StorageID)
		if !ok || !storage.Enabled {
			writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "unknown or disabled storage"})
			return
		}
		payload.Root = storage.Path
	}
	if err := s.ftpUsers.UpsertWithStorage(payload.Username, payload.Password, payload.Root, payload.StorageID, payload.CanRead, payload.CanWrite, payload.Enabled); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.logger.Printf("FTP user saved username=%q read=%t write=%t enabled=%t", payload.Username, payload.CanRead, payload.CanWrite, payload.Enabled)
	writeJSON(writer, http.StatusOK, map[string]any{"users": s.ftpUsers.List()})
}
func (s *Server) deleteFTPUser(writer http.ResponseWriter, request *http.Request) {
	if !s.ftpAvailable(writer) {
		return
	}
	username := strings.TrimSpace(request.URL.Query().Get("username"))
	if username == "" {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "FTP username is required"})
		return
	}
	if err := s.ftpUsers.Delete(username); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSON(writer, http.StatusNotFound, map[string]string{"error": "FTP user not found"})
		} else {
			writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not delete FTP user"})
		}
		return
	}
	s.logger.Printf("FTP user deleted username=%q", username)
	writer.WriteHeader(http.StatusNoContent)
}
func (s *Server) setFTPEnabled(writer http.ResponseWriter, enabled bool) {
	if !s.ftpAvailable(writer) {
		return
	}
	previous := s.ftp.Config()
	config := previous
	config.Enabled = enabled
	if err := s.ftp.ApplyConfig(config); err != nil {
		writeJSON(writer, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if err := managedftp.SaveConfig(s.ftpConfigPath, config); err != nil {
		_ = s.ftp.ApplyConfig(previous)
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "FTP state could not be persisted"})
		return
	}
	writeJSON(writer, http.StatusOK, s.ftp.Status())
}
func (s *Server) startFTP(writer http.ResponseWriter, _ *http.Request) { s.setFTPEnabled(writer, true) }
func (s *Server) stopFTP(writer http.ResponseWriter, _ *http.Request)  { s.setFTPEnabled(writer, false) }
func (s *Server) restartFTP(writer http.ResponseWriter, _ *http.Request) {
	if !s.ftpAvailable(writer) {
		return
	}
	config := s.ftp.Config()
	if !config.Enabled {
		writeJSON(writer, http.StatusConflict, map[string]string{"error": "FTP service is disabled"})
		return
	}
	if err := s.ftp.ApplyConfig(config); err != nil {
		writeJSON(writer, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, s.ftp.Status())
}

func (s *Server) getFTPCertificate(writer http.ResponseWriter, _ *http.Request) {
	if !s.ftpAvailable(writer) {
		return
	}
	info, err := managedftp.InspectCertificate(s.ftp.Config().CertificatePath)
	if err != nil {
		writeJSON(writer, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, info)
}

func (s *Server) ftpCertificatePaths() (string, string) {
	directory := filepath.Join(filepath.Dir(s.ftpConfigPath), "ftp-tls")
	if absolute, err := filepath.Abs(directory); err == nil {
		directory = absolute
	}
	return filepath.Join(directory, "ftp.crt"), filepath.Join(directory, "ftp.key")
}

func (s *Server) applyFTPCertificate(writer http.ResponseWriter, certificatePath, keyPath string) bool {
	previous := s.ftp.Config()
	config := previous
	config.CertificatePath, config.PrivateKeyPath = certificatePath, keyPath
	if err := s.ftp.ApplyConfig(config); err != nil {
		writeJSON(writer, http.StatusConflict, map[string]string{"error": err.Error()})
		return false
	}
	if err := managedftp.SaveConfig(s.ftpConfigPath, config); err != nil {
		_ = s.ftp.ApplyConfig(previous)
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "FTP certificate paths could not be persisted"})
		return false
	}
	return true
}

func (s *Server) generateFTPCertificate(writer http.ResponseWriter, request *http.Request) {
	if !s.ftpAvailable(writer) {
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 32<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var payload struct {
		Names     []string `json:"names"`
		ValidDays int      `json:"validDays"`
	}
	if err := decoder.Decode(&payload); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid FTP certificate request"})
		return
	}
	certificatePath, keyPath := s.ftpCertificatePaths()
	info, err := managedftp.GenerateSelfSignedCertificate(certificatePath, keyPath, payload.Names, payload.ValidDays)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !s.applyFTPCertificate(writer, certificatePath, keyPath) {
		return
	}
	s.logger.Printf("FTP self-signed certificate generated names=%d valid_until=%s", len(payload.Names), info.NotAfter.Format("2006-01-02"))
	writeJSON(writer, http.StatusOK, info)
}

func (s *Server) importFTPCertificate(writer http.ResponseWriter, request *http.Request) {
	if !s.ftpAvailable(writer) {
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 3<<20)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var payload struct {
		Certificate string `json:"certificate"`
		PrivateKey  string `json:"privateKey"`
	}
	if err := decoder.Decode(&payload); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid FTP certificate import"})
		return
	}
	certificatePath, keyPath := s.ftpCertificatePaths()
	if err := managedftp.InstallCertificate(certificatePath, keyPath, []byte(payload.Certificate), []byte(payload.PrivateKey)); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if !s.applyFTPCertificate(writer, certificatePath, keyPath) {
		return
	}
	info, err := managedftp.InspectCertificate(certificatePath)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.logger.Printf("FTP certificate imported valid_until=%s", info.NotAfter.Format("2006-01-02"))
	writeJSON(writer, http.StatusOK, info)
}
