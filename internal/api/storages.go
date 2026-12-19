package api

import (
	"encoding/json"
	"net/http"

	"helenatrix/internal/auditlog"
	"helenatrix/internal/filestorage"
)

type storageDocument struct {
	DefaultAction string                `json:"defaultAction" yaml:"defaultAction"`
	Storages      []filestorage.Storage `json:"storages" yaml:"storages"`
	Rules         []filestorage.Rule    `json:"rules" yaml:"rules"`
}

func (s *Server) listStorages(w http.ResponseWriter, _ *http.Request) {
	if s.storages == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "storage registry is unavailable"})
		return
	}
	d, stores, rules := s.storages.Snapshot()
	writeJSON(w, http.StatusOK, storageDocument{d, stores, rules})
}

func (s *Server) replaceStorages(w http.ResponseWriter, r *http.Request) {
	if s.storages == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "storage registry is unavailable"})
		return
	}
	var payload storageDocument
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid storage configuration", "detail": err.Error()})
		return
	}
	requested := map[string]filestorage.Storage{}
	for _, storage := range payload.Storages {
		requested[storage.ID] = storage
	}
	if s.ftpUsers != nil {
		for _, user := range s.ftpUsers.List() {
			if user.StorageID != "" {
				if _, ok := requested[user.StorageID]; !ok {
					writeJSON(w, http.StatusConflict, map[string]string{"error": "storage is assigned to a transfer user", "detail": user.Username + " uses " + user.StorageID})
					return
				}
			}
		}
	}
	if err := s.storages.Replace(payload.DefaultAction, payload.Storages, payload.Rules); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "storage configuration rejected", "detail": err.Error()})
		return
	}
	if s.ftpUsers != nil {
		for _, user := range s.ftpUsers.List() {
			if storage, ok := s.storages.Get(user.StorageID); ok && storage.Path != user.Root {
				if err := s.ftpUsers.UpsertWithStorage(user.Username, "", storage.Path, user.StorageID, user.CanRead, user.CanWrite, user.Enabled); err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "storage saved but transfer user migration failed", "detail": err.Error()})
					return
				}
			}
		}
	}
	if storage, ok := s.storages.Get("tftp-download"); ok {
		if err := s.tftp.SetRoot(storage.Path); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "storage saved but TFTP download binding failed", "detail": err.Error()})
			return
		}
	}
	if storage, ok := s.storages.Get("tftp-upload"); ok {
		if err := s.tftp.SetUploadRoot(storage.Path); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "storage saved but TFTP upload binding failed", "detail": err.Error()})
			return
		}
	}
	if s.audit != nil {
		_ = s.audit.Append(auditlog.Entry{Username: "system", Action: "storage.configuration-update", Target: "storages"})
	}
	d, stores, rules := s.storages.Snapshot()
	writeJSON(w, http.StatusOK, storageDocument{d, stores, rules})
}
