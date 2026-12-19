package api

import (
	"errors"
	"net/http"

	"helenatrix/internal/mountedbackup"
)

func (s *Server) currentMountedBackupConfig() (mountedbackup.Config, error) {
	configuration, err := s.currentConfiguration()
	if err != nil {
		return mountedbackup.Config{}, err
	}
	if !configuration.MountedBackupEnabled {
		return mountedbackup.Config{}, errors.New("mounted backup target is disabled")
	}
	config := mountedbackup.Config{Path: configuration.MountedBackupPath, Subdirectory: configuration.MountedBackupSubdir}
	if err := config.Normalize(); err != nil {
		return mountedbackup.Config{}, err
	}
	return config, nil
}

func (s *Server) testMountedBackup(writer http.ResponseWriter, _ *http.Request) {
	config, err := s.currentMountedBackupConfig()
	var status mountedbackup.Status
	if err == nil {
		status, err = mountedbackup.Test(config)
	}
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, status)
}

func (s *Server) uploadBackupToMountedTarget(writer http.ResponseWriter, request *http.Request) {
	name := request.URL.Query().Get("name")
	localPath, ok := s.safeBackupPath(name)
	if !ok {
		writeJSON(writer, http.StatusNotFound, map[string]string{"error": "backup not found"})
		return
	}
	config, err := s.currentMountedBackupConfig()
	if err == nil {
		err = mountedbackup.Upload(config, localPath)
	}
	if err != nil {
		writeJSON(writer, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"copied": true, "name": name})
}
