package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"helenatrix/internal/auditlog"
	"helenatrix/internal/filestorage"
	managedftp "helenatrix/internal/ftpserver"
	installation "helenatrix/internal/installation"
	"helenatrix/internal/monitoring"
	"helenatrix/internal/operations"
	managedsftp "helenatrix/internal/sftpserver"
	remotesyslog "helenatrix/internal/syslog"
	"helenatrix/internal/tftp"
	"helenatrix/internal/updatecheck"
)

const maxUploadSize int64 = 1 << 30

type Server struct {
	address         string
	tftp            *tftp.Server
	logger          *log.Logger
	configPath      string
	syslog          *remotesyslog.Writer
	monitor         *monitoring.Monitor
	identity        *installation.Manager
	ftp             *managedftp.Server
	ftpUsers        *managedftp.UserStore
	ftpConfigPath   string
	sftp            *managedsftp.Server
	sftpConfigPath  string
	audit           *auditlog.Log
	monitorOnce     sync.Once
	storageMu       sync.RWMutex
	storages        *filestorage.Registry
	backupMu        sync.RWMutex
	backupDir       string
	operationMu     sync.RWMutex
	webMu           sync.RWMutex
	webProtocol     string
	updates         *updatecheck.Checker
	operationsMu    sync.RWMutex
	operationsCfg   operations.Config
	operationsLast  operations.Status
	operationAlerts map[string]bool
}

func (s *Server) SetConfigPath(path string)                        { s.configPath = path }
func (s *Server) SetBackupDir(path string)                         { s.backupDir = path }
func (s *Server) SetSyslog(writer *remotesyslog.Writer)            { s.syslog = writer }
func (s *Server) SetAuditLog(audit *auditlog.Log)                  { s.audit = audit }
func (s *Server) SetIdentityManager(manager *installation.Manager) { s.identity = manager }
func (s *Server) SetFTP(server *managedftp.Server, users *managedftp.UserStore, configPath string) {
	s.ftp, s.ftpUsers, s.ftpConfigPath = server, users, configPath
}
func (s *Server) SetSFTP(server *managedsftp.Server, configPath string) {
	s.sftp, s.sftpConfigPath = server, configPath
}
func (s *Server) SetStorageRegistry(registry *filestorage.Registry) { s.storages = registry }
func (s *Server) SetWebProtocol(protocol string) {
	s.webMu.Lock()
	s.webProtocol = protocol
	s.webMu.Unlock()
}
func (s *Server) SetUpdateChecker(checker *updatecheck.Checker) { s.updates = checker }

func (s *Server) currentWebProtocol() string {
	s.webMu.RLock()
	defer s.webMu.RUnlock()
	if s.webProtocol == "https" {
		return "https"
	}
	return "http"
}

type File struct {
	Path       string    `json:"path"`
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modifiedAt"`
}

func New(address string, tftpServer *tftp.Server, logger *log.Logger) *Server {
	if address == "" {
		address = "127.0.0.1:8081"
	}
	if logger == nil {
		logger = log.Default()
	}
	return &Server{address: address, tftp: tftpServer, logger: logger, monitor: monitoring.New(tftpServer.NetworkBytesSent), webProtocol: "http", operationAlerts: map[string]bool{}}
}

func (s *Server) Serve(ctx context.Context) error {
	s.monitorOnce.Do(func() { go s.monitor.Start(ctx) })
	go s.monitorOperations(ctx)
	listener, err := net.Listen("tcp", s.address)
	if err != nil {
		return fmt.Errorf("listen on API address %s: %w", s.address, err)
	}

	httpServer := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = httpServer.Shutdown(shutdownCtx)
		case <-done:
		}
	}()

	s.logger.Printf("REST API listening on http://%s", listener.Addr())
	err = httpServer.Serve(listener)
	close(done)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health/live", s.healthLive)
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/status", s.status)
	mux.HandleFunc("GET /api/metrics", s.metrics)
	mux.HandleFunc("GET /api/config", s.getConfiguration)
	mux.HandleFunc("GET /api/config/backup-schedule", s.getBackupSchedule)
	mux.HandleFunc("GET /api/backup-status", s.getBackupStatus)
	mux.HandleFunc("POST /api/backup-status", s.updateBackupStatus)
	mux.HandleFunc("GET /api/backups", s.listBackups)
	mux.HandleFunc("GET /api/backups/download", s.downloadBackup)
	mux.HandleFunc("POST /api/backups/actions", s.requestBackupAction)
	mux.HandleFunc("GET /api/backups/operation", s.getBackupOperation)
	mux.HandleFunc("POST /api/backups/operation", s.updateBackupOperation)
	mux.HandleFunc("POST /api/backups/sftp/key", s.uploadSFTPKey)
	mux.HandleFunc("POST /api/backups/sftp/test", s.testSFTP)
	mux.HandleFunc("POST /api/backups/sftp/discover-host-key", s.discoverSFTPHostKey)
	mux.HandleFunc("POST /api/backups/sftp/upload", s.uploadBackupToSFTP)
	mux.HandleFunc("POST /api/backups/mounted/test", s.testMountedBackup)
	mux.HandleFunc("POST /api/backups/mounted/upload", s.uploadBackupToMountedTarget)
	mux.HandleFunc("PUT /api/config", s.updateConfiguration)
	mux.HandleFunc("GET /api/config/backup", s.exportConfigurationBackup)
	mux.HandleFunc("POST /api/config/backup", s.exportConfigurationBackup)
	mux.HandleFunc("POST /api/config/inspect", s.inspectConfigurationBackup)
	mux.HandleFunc("POST /api/config/restore", s.importConfigurationBackup)
	mux.HandleFunc("POST /api/start", s.startTFTP)
	mux.HandleFunc("POST /api/stop", s.stopTFTP)
	mux.HandleFunc("POST /api/restart", s.restartTFTP)
	mux.HandleFunc("GET /api/ftp/status", s.ftpStatus)
	mux.HandleFunc("GET /api/ftp/config", s.getFTPConfiguration)
	mux.HandleFunc("PUT /api/ftp/config", s.updateFTPConfiguration)
	mux.HandleFunc("GET /api/ftp/users", s.listFTPUsers)
	mux.HandleFunc("POST /api/ftp/users", s.upsertFTPUser)
	mux.HandleFunc("DELETE /api/ftp/users", s.deleteFTPUser)
	mux.HandleFunc("POST /api/ftp/start", s.startFTP)
	mux.HandleFunc("POST /api/ftp/stop", s.stopFTP)
	mux.HandleFunc("POST /api/ftp/restart", s.restartFTP)
	mux.HandleFunc("GET /api/ftp/certificate", s.getFTPCertificate)
	mux.HandleFunc("POST /api/ftp/certificate/generate", s.generateFTPCertificate)
	mux.HandleFunc("POST /api/ftp/certificate/import", s.importFTPCertificate)
	mux.HandleFunc("GET /api/sftp/status", s.sftpStatus)
	mux.HandleFunc("GET /api/sftp/config", s.getSFTPConfiguration)
	mux.HandleFunc("PUT /api/sftp/config", s.updateSFTPConfiguration)
	mux.HandleFunc("POST /api/sftp/start", s.startSFTP)
	mux.HandleFunc("POST /api/sftp/stop", s.stopSFTP)
	mux.HandleFunc("POST /api/sftp/restart", s.restartSFTP)
	mux.HandleFunc("POST /api/syslog/test", s.testSyslog)
	mux.HandleFunc("POST /api/log", s.externalLog)
	mux.HandleFunc("GET /api/audit", s.auditEntries)
	mux.HandleFunc("GET /api/transfers", s.transfers)
	mux.HandleFunc("GET /api/transfers/active", s.activeTransfers)
	mux.HandleFunc("GET /api/files", s.files)
	mux.HandleFunc("POST /api/files", s.uploadFile)
	mux.HandleFunc("GET /api/files/download", s.downloadFile)
	mux.HandleFunc("DELETE /api/files", s.deleteFile)
	mux.HandleFunc("PATCH /api/files", s.renameFile)
	mux.HandleFunc("GET /api/storages", s.listStorages)
	mux.HandleFunc("PUT /api/storages", s.replaceStorages)
	mux.HandleFunc("GET /api/events", s.events)
	mux.HandleFunc("GET /api/update", s.updateStatus)
	mux.HandleFunc("POST /api/update/stage", s.stageUpdate)
	mux.HandleFunc("POST /api/update/install", s.requestUpdateInstall)
	mux.HandleFunc("GET /api/update/install", s.updateInstallStatus)
	mux.HandleFunc("GET /api/support/preview", s.supportPreview)
	mux.HandleFunc("GET /api/support/bundle", s.supportBundle)
	mux.HandleFunc("GET /api/operations/status", s.operationsStatus)
	return s.headers(mux)
}

func (s *Server) updateStatus(writer http.ResponseWriter, request *http.Request) {
	if s.updates == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]string{"error": "update checker is unavailable"})
		return
	}
	result, err := s.updates.Check(request.Context())
	if err != nil {
		s.logger.Printf("update check failed: %v", err)
		s.warnOperationFailure("update-check", err)
		writeJSON(writer, http.StatusBadGateway, map[string]string{"error": "update check failed", "detail": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, result)
}

func (s *Server) stageUpdate(writer http.ResponseWriter, request *http.Request) {
	if s.updates == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]string{"error": "update checker is unavailable"})
		return
	}
	result, err := s.updates.Stage(request.Context())
	if err != nil {
		s.logger.Printf("update staging failed: %v", err)
		s.warnOperationFailure("update-stage", err)
		writeJSON(writer, http.StatusBadGateway, map[string]string{"error": "update staging failed", "detail": err.Error()})
		return
	}
	if s.audit != nil {
		_ = s.audit.Append(auditlog.Entry{CreatedAt: time.Now().UTC(), Username: "system", Action: "update.staged", Target: result.Version, Details: map[string]any{"filename": result.Filename, "sha256": result.SHA256, "size": result.Size}})
	}
	writeJSON(writer, http.StatusCreated, result)
}

func (s *Server) requestUpdateInstall(writer http.ResponseWriter, request *http.Request) {
	if s.updates == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]string{"error": "update checker is unavailable"})
		return
	}
	result, err := s.updates.RequestInstall(request.Context())
	if err != nil {
		s.warnOperationFailure("update-install", err)
		writeJSON(writer, http.StatusConflict, map[string]string{"error": "update installation request failed", "detail": err.Error()})
		return
	}
	if s.audit != nil {
		_ = s.audit.Append(auditlog.Entry{CreatedAt: time.Now().UTC(), Username: "system", Action: "update.install-requested", Target: result.Version, Details: map[string]any{"filename": result.Filename, "sha256": result.SHA256}})
	}
	writeJSON(writer, http.StatusAccepted, result)
}

func (s *Server) updateInstallStatus(writer http.ResponseWriter, _ *http.Request) {
	if s.updates == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]string{"error": "update checker is unavailable"})
		return
	}
	writeJSON(writer, http.StatusOK, s.updates.InstallStatus())
}

func (s *Server) auditEntries(writer http.ResponseWriter, request *http.Request) {
	if s.audit == nil {
		writeJSON(writer, http.StatusOK, map[string]any{"entries": []auditlog.Entry{}})
		return
	}
	limit := 100
	if value := request.URL.Query().Get("limit"); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil && parsed >= 1 && parsed <= 500 {
			limit = parsed
		}
	}
	writeJSON(writer, http.StatusOK, map[string]any{"entries": s.audit.Recent(limit)})
}

func (s *Server) metrics(writer http.ResponseWriter, _ *http.Request) {
	history := s.monitor.Snapshot()
	writeJSON(writer, http.StatusOK, map[string]any{"current": s.monitor.Current(), "history": history, "fullMonitoring": true})
}

func (s *Server) startTFTP(writer http.ResponseWriter, _ *http.Request) {
	if err := s.tftp.Start(); err != nil {
		writeJSON(writer, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"started": true, "tftp": s.tftp.Status()})
}

func (s *Server) stopTFTP(writer http.ResponseWriter, _ *http.Request) {
	if err := s.tftp.Stop(); err != nil {
		writeJSON(writer, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"stopped": true, "tftp": s.tftp.Status()})
}

func (s *Server) restartTFTP(writer http.ResponseWriter, _ *http.Request) {
	if err := s.tftp.Restart(); err != nil {
		writeJSON(writer, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"restarted": true, "tftp": s.tftp.Status()})
}

func (s *Server) getConfiguration(writer http.ResponseWriter, _ *http.Request) {
	configuration, err := s.currentConfiguration()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not read TFTP configuration"})
		return
	}
	writeJSON(writer, http.StatusOK, configuration)
}

func (s *Server) getBackupSchedule(writer http.ResponseWriter, _ *http.Request) {
	configuration, err := s.currentConfiguration()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not read backup schedule"})
		return
	}
	writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprintf(writer, "backup_enabled=%t\nbackup_directory=%s\nbackup_encryption_enabled=%t\nbackup_time=%s\nbackup_retention_days=%d\nbackup_retention_daily=%d\nbackup_retention_weekly=%d\nbackup_retention_monthly=%d\nrehearsal_enabled=%t\nrehearsal_weekday=%d\nrehearsal_time=%s\nsftp_enabled=%t\nmounted_backup_enabled=%t\n",
		configuration.BackupEnabled, configuration.BackupDirectory, *configuration.BackupEncryptionEnabled, configuration.BackupTime, configuration.BackupRetentionDays, configuration.BackupRetentionDaily, configuration.BackupRetentionWeekly, configuration.BackupRetentionMonthly,
		configuration.BackupRehearsalEnabled, configuration.BackupRehearsalWeekday, configuration.BackupRehearsalTime, configuration.SFTPEnabled, configuration.MountedBackupEnabled)
}

func (s *Server) currentConfiguration() (Configuration, error) {
	syslogConfig := remotesyslog.Config{Port: 514, Protocol: "udp", Facility: 16}
	if s.syslog != nil {
		syslogConfig = s.syslog.Config()
	}
	configuration, err := configurationFromState(s.tftp.RuntimeConfig(), syslogConfig, s.tftp.Root(), s.tftp.UploadRoot(), s.currentWebProtocol())
	if err != nil {
		return Configuration{}, err
	}
	backup, err := LoadBackupAutomation(s.configPath)
	if err != nil {
		return Configuration{}, err
	}
	configuration.BackupEnabled = backup.BackupEnabled
	configuration.UpdateCheckEnabled = backup.UpdateCheckEnabled
	configuration.UpdateCheckTime = backup.UpdateCheckTime
	configuration.UpdateCheckOnStartup = backup.UpdateCheckOnStartup
	configuration.BackupDirectory = backup.BackupDirectory
	configuration.BackupEncryptionEnabled = backup.BackupEncryptionEnabled
	configuration.BackupTime = backup.BackupTime
	configuration.BackupRetentionDays = backup.BackupRetentionDays
	configuration.BackupRetentionDaily = backup.BackupRetentionDaily
	configuration.BackupRetentionWeekly = backup.BackupRetentionWeekly
	configuration.BackupRetentionMonthly = backup.BackupRetentionMonthly
	configuration.BackupRehearsalEnabled = backup.BackupRehearsalEnabled
	configuration.BackupRehearsalWeekday = backup.BackupRehearsalWeekday
	configuration.BackupRehearsalTime = backup.BackupRehearsalTime
	configuration.SFTPEnabled = backup.SFTPEnabled
	configuration.SFTPHost = backup.SFTPHost
	configuration.SFTPPort = backup.SFTPPort
	configuration.SFTPUsername = backup.SFTPUsername
	configuration.SFTPRemotePath = backup.SFTPRemotePath
	configuration.SFTPHostKeySHA256 = backup.SFTPHostKeySHA256
	configuration.SFTPTimeoutSeconds = backup.SFTPTimeoutSeconds
	configuration.MountedBackupEnabled = backup.MountedBackupEnabled
	configuration.MountedBackupPath = backup.MountedBackupPath
	configuration.MountedBackupSubdir = backup.MountedBackupSubdir
	configuration.TimeCheckEnabled = backup.TimeCheckEnabled
	configuration.TimeServer = backup.TimeServer
	configuration.TimePort = backup.TimePort
	configuration.MaxClockDriftSeconds = backup.MaxClockDriftSeconds
	configuration.DiskWarningPercent = backup.DiskWarningPercent
	configuration.CertificateWarningDays = backup.CertificateWarningDays
	_, keyErr := os.Stat(filepath.Join(filepath.Dir(s.configPath), "sftp-key"))
	configuration.SFTPKeyConfigured = keyErr == nil
	return configuration, nil
}

func (s *Server) updateConfiguration(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, 64<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var configuration Configuration
	if err := decoder.Decode(&configuration); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid configuration payload"})
		return
	}
	s.applyConfiguration(writer, configuration)
}

func (s *Server) applyConfiguration(writer http.ResponseWriter, configuration Configuration) {
	if err := configuration.normalizeBackupAutomation(); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	webProtocol, err := normalizeWebProtocol(configuration.WebProtocol)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	configuration.WebProtocol = webProtocol
	runtime, err := configuration.runtimeConfig()
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	configuration.AccessDefault = runtime.AccessDefault
	configuration.AccessRules = append([]tftp.AccessRule{}, runtime.AccessRules...)
	syslogConfig, err := configuration.syslogConfig()
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	currentRoot := s.tftp.Root()
	currentUploadRoot := s.tftp.UploadRoot()
	if strings.TrimSpace(configuration.StoragePath) == "" {
		configuration.StoragePath = currentRoot
	}
	storagePath, err := normalizeStoragePath(configuration.StoragePath)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	configuration.StoragePath = storagePath
	if strings.TrimSpace(configuration.UploadPath) == "" {
		configuration.UploadPath = currentUploadRoot
	}
	uploadPath, err := normalizeStoragePath(configuration.UploadPath)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid upload path: " + err.Error()})
		return
	}
	configuration.UploadPath = uploadPath
	storageChanged := !sameStoragePath(currentRoot, storagePath)
	uploadPathChanged := !sameStoragePath(currentUploadRoot, uploadPath)
	pathsChanged := storageChanged || uploadPathChanged
	if pathsChanged {
		s.storageMu.Lock()
		defer s.storageMu.Unlock()
	}
	configuration.SyslogAddress = syslogConfig.Address
	configuration.SyslogPort = syslogConfig.Port
	configuration.SyslogProtocol = syslogConfig.Protocol
	configuration.SyslogFacility = syslogConfig.Facility
	previous := s.tftp.RuntimeConfig()
	previousSyslog := remotesyslog.Config{Port: 514, Protocol: "udp", Facility: 16}
	if s.syslog != nil {
		previousSyslog = s.syslog.Config()
	}
	wasRunning := false
	var migration *storageMigration
	rollbackPaths := func() {
		if !pathsChanged {
			return
		}
		_ = s.tftp.SetRoot(currentRoot)
		_ = s.tftp.SetUploadRoot(currentUploadRoot)
		if migration != nil {
			if rollbackErr := migration.rollback(); rollbackErr != nil {
				s.logger.Printf("rollback storage migration: %v", rollbackErr)
			}
		}
		if wasRunning {
			if startErr := s.tftp.Start(); startErr != nil {
				s.logger.Printf("restart TFTP after storage rollback: %v", startErr)
			}
		}
	}
	if pathsChanged {
		wasRunning = s.tftp.Status().Running
		if wasRunning {
			if err := s.tftp.Stop(); err != nil {
				writeJSON(writer, http.StatusConflict, map[string]string{"error": err.Error()})
				return
			}
		}
		if s.tftp.ActiveRequests() != 0 {
			if wasRunning {
				_ = s.tftp.Start()
			}
			writeJSON(writer, http.StatusConflict, map[string]string{"error": "storage paths cannot be changed while TFTP transfers are active"})
			return
		}
		if storageChanged {
			if configuration.MoveFiles {
				migration, err = migrateStorageContents(currentRoot, storagePath)
			} else {
				err = prepareStorageRoot(storagePath)
			}
		}
		if err == nil && uploadPathChanged {
			err = prepareStorageRoot(uploadPath)
		}
		if err != nil {
			rollbackPaths()
			writeJSON(writer, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		if storageChanged {
			err = s.tftp.SetRoot(storagePath)
		}
		if err == nil && uploadPathChanged {
			err = s.tftp.SetUploadRoot(uploadPath)
		}
		if err != nil {
			rollbackPaths()
			writeJSON(writer, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
	}
	if err := s.tftp.ApplyRuntimeConfig(runtime); err != nil {
		rollbackPaths()
		writeJSON(writer, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	if s.syslog != nil {
		if err := s.syslog.Configure(syslogConfig); err != nil {
			_ = s.tftp.ApplyRuntimeConfig(previous)
			rollbackPaths()
			writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}
	configuration.MoveFiles = false
	persistedConfiguration := configuration
	persistedConfiguration.SFTPKeyConfigured = false
	if err := saveConfiguration(s.configPath, persistedConfiguration); err != nil {
		_ = s.tftp.ApplyRuntimeConfig(previous)
		if s.syslog != nil {
			_ = s.syslog.Configure(previousSyslog)
		}
		rollbackPaths()
		s.logger.Printf("persist TFTP configuration: %v", err)
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not persist configuration"})
		return
	}
	s.configureOperations(configuration)
	if migration != nil {
		if err := migration.commit(); err != nil {
			s.logger.Printf("remove old storage directories: %v", err)
		}
	}
	if pathsChanged && wasRunning {
		if err := s.tftp.Start(); err != nil {
			writeJSON(writer, http.StatusConflict, map[string]string{"error": "configuration saved, but TFTP listener could not be restarted"})
			return
		}
	}
	s.SetWebProtocol(configuration.WebProtocol)
	if s.updates != nil {
		s.updates.SetSchedule(configuration.UpdateSchedule())
	}
	_, keyErr := os.Stat(s.sftpKeyPath())
	configuration.SFTPKeyConfigured = keyErr == nil
	writeJSON(writer, http.StatusOK, configuration)
}

func (s *Server) testSyslog(writer http.ResponseWriter, _ *http.Request) {
	if s.syslog == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]string{"error": "syslog is not configured"})
		return
	}
	if err := s.syslog.Test(); err != nil {
		writeJSON(writer, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]bool{"sent": true})
}

func (s *Server) externalLog(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, 32<<10)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var event struct {
		Action    string         `json:"action"`
		Target    string         `json:"target"`
		Username  string         `json:"username"`
		IPAddress string         `json:"ipAddress"`
		Details   map[string]any `json:"details"`
	}
	if err := decoder.Decode(&event); err != nil || strings.TrimSpace(event.Action) == "" {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid log event"})
		return
	}
	details, _ := json.Marshal(event.Details)
	s.logger.Printf("web audit action=%q target=%q user=%q ip=%q details=%s", event.Action, event.Target, event.Username, event.IPAddress, details)
	writeJSON(writer, http.StatusAccepted, map[string]bool{"logged": true})
}

func (s *Server) downloadFile(writer http.ResponseWriter, request *http.Request) {
	s.storageMu.RLock()
	defer s.storageMu.RUnlock()
	root, err := s.fileRoot(request, false)
	if err != nil {
		writeFileError(writer, err)
		return
	}
	path, info, err := s.resolveFile(root, request.URL.Query().Get("path"))
	if err != nil {
		writeFileError(writer, err)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		writeFileError(writer, err)
		return
	}
	defer file.Close()
	disposition := mime.FormatMediaType("attachment", map[string]string{"filename": info.Name()})
	writer.Header().Set("Content-Disposition", disposition)
	writer.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(writer, request, info.Name(), info.ModTime(), file)
}

func (s *Server) deleteFile(writer http.ResponseWriter, request *http.Request) {
	s.storageMu.RLock()
	defer s.storageMu.RUnlock()
	root, err := s.fileRoot(request, true)
	if err != nil {
		writeFileError(writer, err)
		return
	}
	path, _, err := s.resolveFile(root, request.URL.Query().Get("path"))
	if err != nil {
		writeFileError(writer, err)
		return
	}
	if err := os.Remove(path); err != nil {
		writeFileError(writer, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (s *Server) renameFile(writer http.ResponseWriter, request *http.Request) {
	s.storageMu.RLock()
	defer s.storageMu.RUnlock()
	request.Body = http.MaxBytesReader(writer, request.Body, 16<<10)
	var payload struct {
		Path    string `json:"path"`
		NewName string `json:"newName"`
	}
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&payload); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	root, err := s.fileRoot(request, true)
	if err != nil {
		writeFileError(writer, err)
		return
	}
	source, info, err := s.resolveFile(root, payload.Path)
	if err != nil {
		writeFileError(writer, err)
		return
	}
	newName, err := safeUploadName(payload.NewName)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	destination := filepath.Join(filepath.Dir(source), newName)
	relative, err := filepath.Rel(root, destination)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid destination"})
		return
	}
	if _, err := os.Lstat(destination); err == nil {
		writeJSON(writer, http.StatusConflict, map[string]string{"error": "file already exists"})
		return
	} else if !os.IsNotExist(err) {
		writeFileError(writer, err)
		return
	}
	if err := os.Rename(source, destination); err != nil {
		writeFileError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"file": File{
		Path:       filepath.ToSlash(filepath.Join(filepath.Dir(payload.Path), newName)),
		Size:       info.Size(),
		ModifiedAt: info.ModTime().UTC(),
	}})
}

func (s *Server) resolveFile(root, requested string) (string, os.FileInfo, error) {
	if requested == "" || filepath.IsAbs(requested) || strings.ContainsRune(requested, '\x00') {
		return "", nil, errInvalidFilePath
	}
	requested = filepath.FromSlash(strings.ReplaceAll(requested, "\\", "/"))
	candidate := filepath.Clean(filepath.Join(root, requested))
	relative, err := filepath.Rel(root, candidate)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", nil, errInvalidFilePath
	}
	current := root
	for _, component := range strings.Split(relative, string(filepath.Separator)) {
		if component == "" || component == "." {
			continue
		}
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if err != nil {
			return "", nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", nil, errInvalidFilePath
		}
	}
	info, err := os.Stat(candidate)
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() {
		return "", nil, errInvalidFilePath
	}
	return candidate, info, nil
}

var errInvalidFilePath = errors.New("invalid file path")

func (s *Server) fileRoot(request *http.Request, write bool) (string, error) {
	id := strings.TrimSpace(request.URL.Query().Get("storage"))
	if id == "" || s.storages == nil {
		return s.tftp.Root(), nil
	}
	storage, ok := s.storages.Get(id)
	if !ok || !storage.Enabled || (write && storage.ReadOnly) {
		return "", errInvalidFilePath
	}
	return storage.Path, nil
}

func writeFileError(writer http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, os.ErrNotExist):
		writeJSON(writer, http.StatusNotFound, map[string]string{"error": "file not found"})
	case errors.Is(err, errInvalidFilePath):
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid file path"})
	default:
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "file operation failed"})
	}
}

func (s *Server) uploadFile(writer http.ResponseWriter, request *http.Request) {
	s.storageMu.RLock()
	defer s.storageMu.RUnlock()
	root, err := s.fileRoot(request, true)
	if err != nil {
		writeFileError(writer, err)
		return
	}
	storageID := strings.TrimSpace(request.URL.Query().Get("storage"))
	if storageID == "" {
		storageID = "tftp-download"
	}
	request.Body = http.MaxBytesReader(writer, request.Body, maxUploadSize+(10<<20))
	reader, err := request.MultipartReader()
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "multipart upload required"})
		return
	}

	for {
		part, partErr := reader.NextPart()
		if errors.Is(partErr, io.EOF) {
			break
		}
		if partErr != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid multipart upload"})
			return
		}
		if part.FormName() != "file" || part.FileName() == "" {
			_ = part.Close()
			continue
		}

		name, err := safeUploadName(part.FileName())
		if err != nil {
			_ = part.Close()
			writeJSON(writer, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		target := filepath.Join(root, name)
		if info, err := os.Lstat(target); err == nil && (!info.Mode().IsRegular() || s.storages == nil) {
			_ = part.Close()
			writeJSON(writer, http.StatusConflict, map[string]string{"error": "target exists or is not a regular file"})
			return
		} else if err != nil && !os.IsNotExist(err) {
			_ = part.Close()
			writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not check target file"})
			return
		}

		temporary, err := os.CreateTemp(root, ".upload-*")
		if err != nil {
			_ = part.Close()
			writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not create upload"})
			return
		}
		temporaryName := temporary.Name()
		keep := false
		defer func() {
			_ = temporary.Close()
			if !keep {
				_ = os.Remove(temporaryName)
			}
		}()

		written, copyErr := io.Copy(temporary, io.LimitReader(part, maxUploadSize+1))
		_ = part.Close()
		if copyErr != nil || written > maxUploadSize {
			writeJSON(writer, http.StatusRequestEntityTooLarge, map[string]string{"error": "file exceeds 1 GiB upload limit"})
			return
		}
		if err := temporary.Sync(); err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not persist upload"})
			return
		}
		if err := temporary.Close(); err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not close upload"})
			return
		}
		if err := os.Chmod(temporaryName, 0o640); err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not secure upload"})
			return
		}
		commit := func() error { return replaceManagedFile(temporaryName, target) }
		if s.storages != nil {
			err = s.storages.CommitStore(storageID, target, written, commit)
		} else {
			err = commit()
		}
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not publish upload"})
			return
		}
		_ = os.Remove(temporaryName)
		keep = true
		writeJSON(writer, http.StatusCreated, map[string]any{"file": File{Path: name, Size: written, ModifiedAt: time.Now().UTC()}})
		return
	}
	writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "missing file field"})
}

func safeUploadName(value string) (string, error) {
	value = strings.TrimSpace(value)
	name := filepath.Base(filepath.FromSlash(strings.ReplaceAll(value, "\\", "/")))
	if name == "" || name == "." || name == ".." || strings.ContainsRune(name, '\x00') {
		return "", errors.New("invalid filename")
	}
	if strings.HasPrefix(name, ".upload-") {
		return "", errors.New("reserved filename")
	}
	return name, nil
}

func (s *Server) status(writer http.ResponseWriter, _ *http.Request) {
	active, completed, failed := s.tftp.TransferCounts()
	result := map[string]any{
		"tftp": s.tftp.Status(),
		"transfers": map[string]int{
			"active": active, "completed": completed, "failed": failed,
		},
	}
	if s.updates != nil {
		result["update"] = s.updates.Summary()
	}
	if s.ftp != nil {
		result["ftp"] = s.ftp.Status()
	}
	writeJSON(writer, http.StatusOK, result)
}

func (s *Server) transfers(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"transfers": s.tftp.Transfers(false)})
}

func (s *Server) activeTransfers(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{"transfers": s.tftp.Transfers(true)})
}

func (s *Server) files(writer http.ResponseWriter, request *http.Request) {
	s.storageMu.RLock()
	defer s.storageMu.RUnlock()
	root, err := s.fileRoot(request, false)
	if err != nil {
		writeFileError(writer, err)
		return
	}
	files := make([]File, 0)
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, File{Path: filepath.ToSlash(relative), Size: info.Size(), ModifiedAt: info.ModTime().UTC()})
		return nil
	})
	if err != nil {
		s.logger.Printf("list files: %v", err)
		writeJSON(writer, http.StatusInternalServerError, map[string]string{"error": "could not list files"})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"files": files})
}

func (s *Server) events(writer http.ResponseWriter, request *http.Request) {
	flusher, ok := writer.(http.Flusher)
	if !ok {
		http.Error(writer, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	writer.Header().Set("Content-Type", "text/event-stream")
	writer.Header().Set("Cache-Control", "no-cache")
	writer.Header().Set("Connection", "keep-alive")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write([]byte(": connected\n\n"))
	flusher.Flush()

	events, unsubscribe := s.tftp.SubscribeTransfers()
	defer unsubscribe()
	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()

	for {
		select {
		case event, open := <-events:
			if !open {
				return
			}
			payload, err := json.Marshal(event)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(writer, "event: %s\ndata: %s\n\n", event.Type, payload); err != nil {
				return
			}
			flusher.Flush()
		case <-keepAlive.C:
			if _, err := writer.Write([]byte(": keep-alive\n\n")); err != nil {
				return
			}
			flusher.Flush()
		case <-request.Context().Done():
			return
		}
	}
}

func (s *Server) headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("X-Frame-Options", "DENY")
		writer.Header().Set("Referrer-Policy", "no-referrer")
		if origin := request.Header.Get("Origin"); isLocalOrigin(origin) {
			writer.Header().Set("Access-Control-Allow-Origin", origin)
			writer.Header().Set("Vary", "Origin")
		}
		if !strings.HasPrefix(request.URL.Path, "/api/") {
			http.NotFound(writer, request)
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func isLocalOrigin(origin string) bool {
	if origin == "" {
		return false
	}
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}
