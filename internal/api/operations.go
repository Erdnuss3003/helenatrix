package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"helenatrix/internal/auditlog"
	"helenatrix/internal/ftpserver"
	"helenatrix/internal/operations"
)

func (s *Server) SetOperationsConfiguration(configuration Configuration) {
	s.configureOperations(configuration)
}

func (s *Server) configureOperations(configuration Configuration) {
	s.operationsMu.Lock()
	s.operationsCfg = operations.Config{
		TimeCheckEnabled:      configuration.TimeCheckEnabled,
		TimeServer:            configuration.TimeServer,
		TimePort:              configuration.TimePort,
		MaxClockDrift:         time.Duration(configuration.MaxClockDriftSeconds) * time.Second,
		DiskWarningPercent:    float64(configuration.DiskWarningPercent),
		CertificateWarningAge: time.Duration(configuration.CertificateWarningDays) * 24 * time.Hour,
	}
	s.operationsMu.Unlock()
}

func (s *Server) operationsInput() operations.Input {
	s.operationsMu.RLock()
	config := s.operationsCfg
	s.operationsMu.RUnlock()
	paths := []string{s.tftp.Root(), s.tftp.UploadRoot(), s.backupDir}
	if s.storages != nil {
		_, storages, _ := s.storages.Snapshot()
		for _, storage := range storages {
			paths = append(paths, storage.Path)
		}
	}
	certificatePath := ""
	ftpStatus := operations.Service{Name: "ftp", Enabled: false, Running: true}
	if s.ftp != nil {
		status := s.ftp.Status()
		ftpStatus = operations.Service{Name: "ftp", Enabled: status.Enabled, Running: status.Running}
		config := s.ftp.Config()
		if config.Enabled && config.TLSMode != ftpserver.TLSDisabled {
			certificatePath = config.CertificatePath
		}
	}
	sftpStatus := operations.Service{Name: "sftp", Enabled: false, Running: true}
	if s.sftp != nil {
		status := s.sftp.Status()
		sftpStatus = operations.Service{Name: "sftp", Enabled: status.Enabled, Running: status.Running}
	}
	tftpStatus := s.tftp.Status()
	return operations.Input{Config: config, Paths: paths, CertificatePath: certificatePath, Services: []operations.Service{
		{Name: "tftp", Enabled: true, Running: tftpStatus.Running}, ftpStatus, sftpStatus,
	}}
}

func (s *Server) checkOperations(ctx context.Context) operations.Status {
	status := operations.Evaluate(ctx, s.operationsInput())
	s.operationsMu.Lock()
	previous := s.operationAlerts
	if previous == nil {
		previous = map[string]bool{}
	}
	current := map[string]bool{}
	for _, issue := range status.Issues {
		current[issue] = true
		if !previous[issue] {
			s.operationalWarning("operations."+issue, issue)
		}
	}
	for issue := range previous {
		if !current[issue] {
			s.operationalNotice("operations.recovered", issue)
		}
	}
	s.operationAlerts = current
	s.operationsLast = status
	s.operationsMu.Unlock()
	return status
}

func (s *Server) monitorOperations(ctx context.Context) {
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return
	case <-timer.C:
	}
	for {
		checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		s.checkOperations(checkCtx)
		cancel()
		timer.Reset(time.Minute)
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}

func (s *Server) operationsStatus(writer http.ResponseWriter, request *http.Request) {
	ctx, cancel := context.WithTimeout(request.Context(), 5*time.Second)
	defer cancel()
	writeJSON(writer, http.StatusOK, s.checkOperations(ctx))
}

func (s *Server) operationalWarning(action, message string) {
	s.logger.Printf("operational alert action=%s message=%q", action, message)
	if s.syslog != nil {
		_ = s.syslog.Warning(action + ": " + message)
	}
	if s.audit != nil {
		_ = s.audit.Append(auditlog.Entry{CreatedAt: time.Now().UTC(), Username: "system", Action: action, Target: message})
	}
}

func (s *Server) operationalNotice(action, message string) {
	s.logger.Printf("operational recovery action=%s message=%q", action, message)
	if s.audit != nil {
		_ = s.audit.Append(auditlog.Entry{CreatedAt: time.Now().UTC(), Username: "system", Action: action, Target: message})
	}
}

func (s *Server) warnOperationFailure(kind string, err error) {
	if err != nil {
		s.operationalWarning("operation."+kind+".failed", fmt.Sprint(err))
	}
}
