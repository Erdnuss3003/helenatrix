package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.yaml.in/yaml/v3"
	installation "helenatrix/internal/installation"
)

const (
	backupFormat            = "helenatrix-configuration"
	legacyNamedBackupFormat = "tftp-helenatrix-configuration"
	backupVersion           = 3
	userBackupVersion       = 2
	legacyBackupVersion     = 1
	maxBackupSize           = 256 << 10
)

type configurationBackup struct {
	Format            string                       `json:"format" yaml:"format"`
	Version           int                          `json:"version" yaml:"version"`
	ExportedAt        time.Time                    `json:"exportedAt" yaml:"exportedAt"`
	InterfaceLanguage string                       `json:"interfaceLanguage,omitempty" yaml:"interfaceLanguage,omitempty"`
	Configuration     Configuration                `json:"configuration" yaml:"configuration"`
	Users             []backupUser                 `json:"users,omitempty" yaml:"users,omitempty"`
	Identity          *installation.IdentityBackup `json:"identity,omitempty" yaml:"identity,omitempty"`
	StoragePolicy     *storageDocument             `json:"storagePolicy,omitempty" yaml:"storagePolicy,omitempty"`
}

type backupUser struct {
	Username     string `json:"username" yaml:"username"`
	DisplayName  string `json:"displayName" yaml:"displayName"`
	PasswordHash string `json:"passwordHash" yaml:"passwordHash"`
	SystemRole   string `json:"systemRole" yaml:"systemRole"`
	Active       bool   `json:"active" yaml:"active"`
}

func (s *Server) exportConfigurationBackup(writer http.ResponseWriter, request *http.Request) {
	configuration, err := s.currentConfiguration()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not read TFTP configuration"})
		return
	}
	version := legacyBackupVersion
	var interfaceLanguage string
	var users []backupUser
	var backupIdentity *installation.IdentityBackup
	var storagePolicy *storageDocument
	if request.Method == http.MethodPost {
		request.Body = http.MaxBytesReader(writer, request.Body, maxBackupSize)
		decoder := json.NewDecoder(request.Body)
		decoder.DisallowUnknownFields()
		var payload struct {
			InterfaceLanguage string       `json:"interfaceLanguage"`
			Users             []backupUser `json:"users"`
			IncludeIdentity   bool         `json:"includeIdentity"`
		}
		if err := decoder.Decode(&payload); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid backup user payload"})
			return
		}
		var trailing any
		if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
			writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid backup user payload"})
			return
		}
		users = payload.Users
		if s.storages != nil {
			d, stores, rules := s.storages.Snapshot()
			storagePolicy = &storageDocument{d, stores, rules}
		}
		interfaceLanguage = payload.InterfaceLanguage
		if interfaceLanguage != "de" && interfaceLanguage != "en" {
			writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "unsupported interface language"})
			return
		}
		version = userBackupVersion
		if payload.IncludeIdentity {
			if s.identity == nil {
				writeJSON(writer, http.StatusServiceUnavailable, map[string]string{"error": "identity manager is unavailable"})
				return
			}
			identity, err := s.identity.BackupIdentity()
			if err != nil {
				writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not export installation identity"})
				return
			}
			backupIdentity = &identity
			version = backupVersion
		}
	}
	backup := configurationBackup{
		Format: backupFormat, Version: version, ExportedAt: time.Now().UTC(), InterfaceLanguage: interfaceLanguage, Configuration: configuration, Users: users, Identity: backupIdentity, StoragePolicy: storagePolicy,
	}
	writer.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	writer.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="helenatrix-config-%s.yaml"`, time.Now().UTC().Format("20060102-150405")))
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(http.StatusOK)
	encoder := yaml.NewEncoder(writer)
	encoder.SetIndent(2)
	if err := encoder.Encode(backup); err != nil {
		s.logger.Printf("export configuration backup: %v", err)
	}
	_ = encoder.Close()
}

func (s *Server) importConfigurationBackup(writer http.ResponseWriter, request *http.Request) {
	backup, ok := decodeConfigurationBackup(writer, request)
	if !ok {
		return
	}
	backup.Configuration.MoveFiles = false
	backup.Configuration.SFTPKeyConfigured = false
	if backup.StoragePolicy != nil && s.storages != nil {
		if err := s.storages.Replace(backup.StoragePolicy.DefaultAction, backup.StoragePolicy.Storages, backup.StoragePolicy.Rules); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid storage policy", "detail": err.Error()})
			return
		}
		if storage, ok := s.storages.Get("tftp-download"); ok {
			backup.Configuration.StoragePath = storage.Path
		}
		if storage, ok := s.storages.Get("tftp-upload"); ok {
			backup.Configuration.UploadPath = storage.Path
		}
	}
	if backup.Identity != nil {
		if s.identity == nil {
			writeJSON(writer, http.StatusServiceUnavailable, map[string]string{"error": "identity manager is unavailable"})
			return
		}
		if err := s.identity.RestoreIdentity(*backup.Identity); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		s.logger.Printf("installation identity restored from backup")
	}
	s.applyConfiguration(writer, backup.Configuration)
}

func (s *Server) inspectConfigurationBackup(writer http.ResponseWriter, request *http.Request) {
	backup, ok := decodeConfigurationBackup(writer, request)
	if !ok {
		return
	}
	writeJSON(writer, http.StatusOK, backup)
}

func decodeConfigurationBackup(writer http.ResponseWriter, request *http.Request) (configurationBackup, bool) {
	request.Body = http.MaxBytesReader(writer, request.Body, maxBackupSize)
	decoder := yaml.NewDecoder(request.Body)
	decoder.KnownFields(true)
	var backup configurationBackup
	if err := decoder.Decode(&backup); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid YAML backup"})
		return configurationBackup{}, false
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "backup must contain exactly one YAML document"})
		return configurationBackup{}, false
	}
	if backup.Format != backupFormat && backup.Format != legacyNamedBackupFormat {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "unsupported backup format"})
		return configurationBackup{}, false
	}
	if backup.Version != legacyBackupVersion && backup.Version != userBackupVersion && backup.Version != backupVersion {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "unsupported backup version"})
		return configurationBackup{}, false
	}
	if backup.Version == legacyBackupVersion && (len(backup.Users) != 0 || backup.InterfaceLanguage != "") {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "version 1 backups cannot contain users or an interface language"})
		return configurationBackup{}, false
	}
	if backup.Version < backupVersion && backup.Identity != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "installation identity requires backup version 3"})
		return configurationBackup{}, false
	}
	if backup.Version == backupVersion && backup.Identity == nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "version 3 backup must contain an installation identity"})
		return configurationBackup{}, false
	}
	if backup.InterfaceLanguage != "" && backup.InterfaceLanguage != "de" && backup.InterfaceLanguage != "en" {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "unsupported interface language"})
		return configurationBackup{}, false
	}
	return backup, true
}
