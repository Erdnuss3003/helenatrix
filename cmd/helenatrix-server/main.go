package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	adminapi "helenatrix/internal/api"
	"helenatrix/internal/auditlog"
	"helenatrix/internal/filestorage"
	managedftp "helenatrix/internal/ftpserver"
	installation "helenatrix/internal/installation"
	managedsftp "helenatrix/internal/sftpserver"
	remotesyslog "helenatrix/internal/syslog"
	"helenatrix/internal/tftp"
	"helenatrix/internal/updatecheck"
)

var version = "v0.6.0.5"

func main() {
	address := flag.String("address", ":69", "UDP address for the TFTP service")
	root := flag.String("root", "./storage", "directory containing files offered by TFTP")
	uploadRoot := flag.String("upload-root", "./uploads", "directory receiving files uploaded through TFTP")
	timeout := flag.Duration("timeout", tftp.DefaultTimeout, "timeout while waiting for an ACK")
	retries := flag.Int("retries", tftp.DefaultRetries, "number of retries per data block")
	maxTransfers := flag.Int("max-transfers", tftp.DefaultMaxTransfers, "maximum number of concurrent TFTP transfers")
	globalRateMib := flag.Int64("global-rate-mib", 0, "maximum aggregate download rate in MiB/s (0 = unlimited)")
	connectionRateMib := flag.Int64("connection-rate-mib", 0, "maximum download rate per connection in MiB/s (0 = unlimited)")
	apiAddress := flag.String("api-address", "127.0.0.1:8081", "TCP address for the local REST API")
	configPath := flag.String("config", "./config/helenatrix.json", "persistent Helenatrix configuration file")
	installationIDPath := flag.String("installation-id", "./config/installation-id", "persistent installation ID file")
	backupDir := flag.String("backup-dir", "./backups", "read-only directory containing encrypted appliance backups")
	ftpConfigPath := flag.String("ftp-config", "./config/ftp.json", "persistent FTP/FTPS configuration file")
	ftpUsersPath := flag.String("ftp-users", "./config/ftp-users.json", "persistent FTP/FTPS user database")
	sftpConfigPath := flag.String("sftp-config", "./config/sftp.json", "persistent SFTP configuration file")
	storagesPath := flag.String("storages", "./config/storages.json", "persistent storage and cross-protocol access policy")
	storageAllowedRoots := flag.String("storage-allowed-roots", "", "comma-separated directories below which managed storages may be created")
	auditPath := flag.String("audit-log", "./config/service-audit.jsonl", "persistent service audit log")
	updateManifestURL := flag.String("update-manifest-url", "", "HTTPS URL of the Helenatrix update manifest")
	updateChannel := flag.String("update-channel", "stable", "update channel (stable or lab)")
	updateToken := flag.String("update-token", "", "bearer token for the Helenatrix update service")
	updatePublicKey := flag.String("update-public-key", "", "base64 encoded Ed25519 update signing public key")
	updateStagingDir := flag.String("update-staging-dir", "./updates", "directory for verified staged update artifacts")
	updateAllowHTTP := flag.Bool("update-allow-http", false, "allow HTTP update service URLs for isolated lab environments")
	flag.Parse()

	bootstrapLogger := log.New(os.Stdout, "tftp: ", log.Ldate|log.Ltime|log.Lmicroseconds)
	runtimeConfig, err := adminapi.LoadConfiguration(*configPath, tftp.RuntimeConfig{
		Address: *address, Timeout: *timeout, Retries: *retries, MaxTransfers: *maxTransfers,
		GlobalRateLimit: *globalRateMib << 20, ConnectionRateLimit: *connectionRateMib << 20,
	})
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	syslogConfig, err := adminapi.LoadSyslogConfiguration(*configPath)
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	storagePath, err := adminapi.LoadStoragePath(*configPath, *root)
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	uploadPath, err := adminapi.LoadUploadPath(*configPath, *uploadRoot)
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	webProtocol, err := adminapi.LoadWebProtocol(*configPath)
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	syslogWriter, err := remotesyslog.New(syslogConfig, "helenatrix")
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	logger := log.New(io.MultiWriter(os.Stdout, syslogWriter), "tftp: ", log.Ldate|log.Ltime|log.Lmicroseconds)
	ftpLogger := log.New(io.MultiWriter(os.Stdout, syslogWriter), "ftp: ", log.Ldate|log.Ltime|log.Lmicroseconds)
	allowedStorageRoots := []string{}
	for _, value := range strings.Split(*storageAllowedRoots, ",") {
		if strings.TrimSpace(value) != "" {
			allowedStorageRoots = append(allowedStorageRoots, strings.TrimSpace(value))
		}
	}
	storageRegistry, err := filestorage.LoadRestricted(*storagesPath, storagePath, uploadPath, allowedStorageRoots)
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	if configured, ok := storageRegistry.Get("tftp-download"); ok {
		storagePath = configured.Path
	}
	if configured, ok := storageRegistry.Get("tftp-upload"); ok {
		uploadPath = configured.Path
	}
	policyDefault, policyStorages, policyRules := storageRegistry.Snapshot()
	if len(policyRules) == 0 && (len(runtimeConfig.AccessRules) > 0 || runtimeConfig.AccessDefault == "deny") {
		for index, legacy := range runtimeConfig.AccessRules {
			name := legacy.Description
			if name == "" {
				name = fmt.Sprintf("Migrierte TFTP-Regel %d", index+1)
			}
			policyRules = append(policyRules, filestorage.Rule{ID: fmt.Sprintf("legacy-tftp-%03d", index+1), Name: name, Network: legacy.Network, StorageID: "*", Protocol: "tftp", Operation: legacy.Direction, Action: legacy.Action, Priority: (index + 1) * 10, Enabled: true})
		}
		if runtimeConfig.AccessDefault != "" {
			policyDefault = runtimeConfig.AccessDefault
		}
		if err := storageRegistry.Replace(policyDefault, policyStorages, policyRules); err != nil {
			bootstrapLogger.Fatal(err)
		}
	}
	// All new access decisions are made by the cross-protocol registry. The
	// legacy fields remain readable for backup compatibility only.
	runtimeConfig.AccessDefault = "allow"
	runtimeConfig.AccessRules = nil
	uploadStorageID := "tftp-upload"
	if _, ok := storageRegistry.Get(uploadStorageID); !ok {
		uploadStorageID = "tftp-download"
	}
	server, err := tftp.NewServer(tftp.Config{
		Address:             runtimeConfig.Address,
		Root:                storagePath,
		UploadRoot:          uploadPath,
		UploadsEnabled:      runtimeConfig.UploadsEnabled,
		Timeout:             runtimeConfig.Timeout,
		Retries:             runtimeConfig.Retries,
		MaxTransfers:        runtimeConfig.MaxTransfers,
		MaxTransferDuration: runtimeConfig.MaxTransferDuration,
		GlobalRateLimit:     runtimeConfig.GlobalRateLimit,
		ConnectionRateLimit: runtimeConfig.ConnectionRateLimit,
		AccessDefault:       runtimeConfig.AccessDefault,
		AccessRules:         runtimeConfig.AccessRules,
		DownloadStorageID:   "tftp-download",
		UploadStorageID:     uploadStorageID,
		AccessEvaluator:     storageRegistry.Allowed,
		StorageResolver:     storageRegistry.ResolveTFTPRequest,
		WritePolicy:         storageRegistry.CanStore,
		WriteCommit:         storageRegistry.CommitStore,
		Logger:              logger,
	})
	if err != nil {
		logger.Fatal(err)
	}
	ftpConfig, err := managedftp.LoadConfig(*ftpConfigPath)
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	if err := managedftp.EnsureInitialTLS(*ftpConfigPath, &ftpConfig, os.Getenv("HELENATRIX_TLS_IP")); err != nil {
		bootstrapLogger.Printf("FTPS certificate setup failed; configure a certificate before enabling FTP: %v", err)
	}
	ftpUsers, err := managedftp.LoadUserStore(*ftpUsersPath)
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	// One-time compatibility migration: existing FTP roots become named
	// storages and users retain their effective directory and permissions.
	defaultAction, knownStorages, storageRules := storageRegistry.Snapshot()
	storageChanged := false
	for _, user := range ftpUsers.List() {
		if user.StorageID != "" {
			continue
		}
		storageID := ""
		for _, candidate := range knownStorages {
			if strings.EqualFold(candidate.Path, user.Root) {
				storageID = candidate.ID
				break
			}
		}
		if storageID == "" {
			storageID = "ftp-" + strings.ToLower(user.Username)
			storageID = strings.Map(func(r rune) rune {
				if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
					return r
				}
				return '-'
			}, storageID)
			knownStorages = append(knownStorages, filestorage.Storage{ID: storageID, Name: "FTP · " + user.Username, Description: "Automatisch aus dem bisherigen FTP-Wurzelpfad übernommen", Path: user.Root, Enabled: true, AllowOverwrite: true})
			storageChanged = true
		}
		if err := ftpUsers.UpsertWithStorage(user.Username, "", user.Root, storageID, user.CanRead, user.CanWrite, user.Enabled); err != nil {
			bootstrapLogger.Fatal(err)
		}
	}
	if storageChanged {
		if err := storageRegistry.Replace(defaultAction, knownStorages, storageRules); err != nil {
			bootstrapLogger.Fatal(err)
		}
	}
	ftpService, err := managedftp.New(ftpConfig, ftpUsers, ftpLogger)
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	ftpService.SetAccessEvaluator(storageRegistry.Allowed)
	ftpService.SetWritePolicy(storageRegistry.CanStore)
	ftpService.SetWriteCommit(storageRegistry.CommitStore)
	sftpConfig, err := managedsftp.LoadConfig(*sftpConfigPath)
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	sftpLogger := log.New(io.MultiWriter(os.Stdout, syslogWriter), "sftp: ", log.Ldate|log.Ltime|log.Lmicroseconds)
	sftpService, err := managedsftp.New(sftpConfig, ftpUsers, sftpLogger)
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	sftpService.SetAccessEvaluator(storageRegistry.Allowed)
	sftpService.SetWritePolicy(storageRegistry.CanStore)
	sftpService.SetWriteCommit(storageRegistry.CommitStore)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	apiServer := adminapi.New(*apiAddress, server, logger)
	apiServer.SetStorageRegistry(storageRegistry)
	identityManager, err := installation.NewManager(*installationIDPath)
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	updateChecker, err := updatecheck.NewSecure(updatecheck.Options{
		InstallationID: identityManager.ID(),
		CurrentVersion: version, ManifestURL: *updateManifestURL, Channel: *updateChannel,
		Token: *updateToken, PublicKey: *updatePublicKey, StagingDir: *updateStagingDir, AllowHTTP: *updateAllowHTTP,
	})
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	apiServer.SetUpdateChecker(updateChecker)
	updateLocation, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	updateConfiguration, err := adminapi.LoadBackupAutomation(*configPath)
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	updateChecker.SetSchedule(updateConfiguration.UpdateSchedule())
	go updateChecker.RunDaily(ctx, updateLocation, func(err error) {
		logger.Printf("scheduled update check failed: %v", err)
	})
	audit, err := auditlog.Open(*auditPath, 5000)
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	apiServer.SetAuditLog(audit)
	apiServer.SetIdentityManager(identityManager)
	apiServer.SetConfigPath(*configPath)
	apiServer.SetBackupDir(*backupDir)
	apiServer.SetSyslog(syslogWriter)
	apiServer.SetWebProtocol(webProtocol)
	apiServer.SetFTP(ftpService, ftpUsers, *ftpConfigPath)
	apiServer.SetSFTP(sftpService, *sftpConfigPath)
	operationsConfiguration, err := adminapi.LoadBackupAutomation(*configPath)
	if err != nil {
		bootstrapLogger.Fatal(err)
	}
	apiServer.SetOperationsConfiguration(operationsConfiguration)
	ftpService.SetTransferHandler(func(event managedftp.TransferEvent) {
		client := event.RemoteAddress
		if event.Username != "" {
			client = event.Username + "@" + event.RemoteAddress
		}
		switch event.Type {
		case "started":
			server.RecordExternalTransferStart(event.ID, client, event.Path, -1, event.Direction, "ftp", event.StartedAt)
			ftpLogger.Printf("transfer.started id=%s protocol=ftp direction=%s user=%q path=%q remote=%s", event.ID, event.Direction, event.Username, event.Path, event.RemoteAddress)
		case "completed", "failed":
			var transferErr error
			if event.Error != "" {
				transferErr = fmt.Errorf("%s", event.Error)
			}
			server.RecordExternalTransferFinish(event.ID, event.Bytes, transferErr)
			ftpLogger.Printf("transfer.%s id=%s protocol=ftp direction=%s user=%q path=%q bytes=%d remote=%s error=%q", event.Type, event.ID, event.Direction, event.Username, event.Path, event.Bytes, event.RemoteAddress, event.Error)
		}
	})
	transferEvents, unsubscribeTransfers := server.SubscribeTransfers()
	defer unsubscribeTransfers()
	go func() {
		for {
			select {
			case event, open := <-transferEvents:
				if !open {
					return
				}
				if event.Type != "completed" && event.Type != "failed" {
					continue
				}
				transfer := event.Transfer
				username, address := auditIdentity(transfer.Client)
				details := map[string]any{
					"protocol": transfer.Protocol, "direction": transfer.Direction,
					"bytes": transfer.TransferredBytes, "status": transfer.Status,
					"durationSeconds": transfer.FinishedAt.Sub(transfer.StartedAt).Seconds(),
				}
				if transfer.Error != "" {
					details["error"] = transfer.Error
				}
				if err := audit.Append(auditlog.Entry{ID: transfer.ID, CreatedAt: transfer.FinishedAt, Username: username, Action: "transfer." + event.Type, Target: transfer.File, IPAddress: address, Details: details}); err != nil {
					logger.Printf("persist transfer audit: %v", err)
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	errors := make(chan error, 4)
	go func() { errors <- server.Serve(ctx) }()
	go func() { errors <- ftpService.Serve(ctx) }()
	go func() { errors <- sftpService.Serve(ctx) }()
	go func() { errors <- apiServer.Serve(ctx) }()

	if err := <-errors; err != nil {
		stop()
		logger.Fatal(fmt.Errorf("service stopped: %w", err))
	}
	stop()
}

func auditIdentity(client string) (string, string) {
	username := ""
	address := client
	if separator := strings.LastIndex(client, "@"); separator >= 0 {
		username, address = client[:separator], client[separator+1:]
	}
	if host, _, err := net.SplitHostPort(address); err == nil {
		address = host
	}
	return username, address
}
