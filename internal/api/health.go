package api

import (
	"errors"
	"io"
	"net/http"
	"os"
	"time"
)

type healthCheck struct {
	Status  string `json:"status"`
	Detail  string `json:"detail,omitempty"`
	Enabled *bool  `json:"enabled,omitempty"`
}

type healthResponse struct {
	Status    string                 `json:"status"`
	CheckedAt string                 `json:"checkedAt"`
	Checks    map[string]healthCheck `json:"checks"`
}

func boolPointer(value bool) *bool { return &value }

func (s *Server) healthLive(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, healthResponse{
		Status:    "healthy",
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
		Checks:    map[string]healthCheck{"goApi": {Status: "healthy"}},
	})
}

func (s *Server) health(writer http.ResponseWriter, _ *http.Request) {
	checks := map[string]healthCheck{"goApi": {Status: "healthy"}}
	overall := "healthy"

	tftpStatus := s.tftp.Status()
	checks["tftpListener"] = listenerHealth(true, tftpStatus.Running)
	if !tftpStatus.Running {
		overall = "unhealthy"
	}

	if s.ftp == nil {
		checks["ftpListener"] = healthCheck{Status: "unavailable"}
		overall = "unhealthy"
	} else {
		status := s.ftp.Status()
		checks["ftpListener"] = listenerHealth(status.Enabled, status.Running)
		if status.Enabled && !status.Running {
			overall = "unhealthy"
		}
	}
	if s.sftp == nil {
		checks["sftpListener"] = healthCheck{Status: "unavailable"}
		overall = "unhealthy"
	} else {
		status := s.sftp.Status()
		checks["sftpListener"] = listenerHealth(status.Enabled, status.Running)
		if status.Enabled && !status.Running {
			overall = "unhealthy"
		}
	}

	volumeStatus, volumeDetail := s.storageHealth()
	checks["storageVolumes"] = healthCheck{Status: volumeStatus, Detail: volumeDetail}
	if volumeStatus != "healthy" {
		overall = "unhealthy"
	}

	code := http.StatusOK
	if overall != "healthy" {
		code = http.StatusServiceUnavailable
	}
	writeJSON(writer, code, healthResponse{Status: overall, CheckedAt: time.Now().UTC().Format(time.RFC3339), Checks: checks})
}

func listenerHealth(enabled, running bool) healthCheck {
	if !enabled {
		return healthCheck{Status: "disabled", Enabled: boolPointer(false)}
	}
	if running {
		return healthCheck{Status: "healthy", Enabled: boolPointer(true)}
	}
	return healthCheck{Status: "unhealthy", Detail: "enabled listener is not running", Enabled: boolPointer(true)}
}

func (s *Server) storageHealth() (string, string) {
	if s.storages == nil {
		return "unavailable", "storage registry is not configured"
	}
	_, storages, _ := s.storages.Snapshot()
	enabled := 0
	for _, storage := range storages {
		if !storage.Enabled {
			continue
		}
		enabled++
		info, err := os.Stat(storage.Path)
		if err != nil || !info.IsDir() {
			return "unhealthy", "an enabled storage volume is unavailable"
		}
		directory, err := os.Open(storage.Path)
		if err != nil {
			return "unhealthy", "an enabled storage volume is not readable"
		}
		_, readErr := directory.Readdirnames(1)
		closeErr := directory.Close()
		if (readErr != nil && !errors.Is(readErr, io.EOF)) || closeErr != nil {
			return "unhealthy", "an enabled storage volume is not readable"
		}
		if storage.ReadOnly {
			continue
		}
		probe, err := os.CreateTemp(storage.Path, ".helenatrix-health-*")
		if err != nil {
			return "unhealthy", "an enabled writable storage volume is not writable"
		}
		probeName := probe.Name()
		if err = probe.Close(); err == nil {
			err = os.Remove(probeName)
		}
		if err != nil {
			_ = os.Remove(probeName)
			return "unhealthy", "an enabled writable storage volume failed its write probe"
		}
	}
	if enabled == 0 {
		return "unhealthy", "no enabled storage volume is configured"
	}
	return "healthy", "storage registry and enabled volumes are readable; writable volumes passed a write probe"
}
