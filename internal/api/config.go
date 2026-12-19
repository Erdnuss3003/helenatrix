package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"helenatrix/internal/updatecheck"
	"net"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	remotesyslog "helenatrix/internal/syslog"
	"helenatrix/internal/tftp"
)

type Configuration struct {
	UpdateCheckEnabled      *bool             `json:"updateCheckEnabled" yaml:"updateCheckEnabled"`
	UpdateCheckTime         string            `json:"updateCheckTime" yaml:"updateCheckTime"`
	UpdateCheckOnStartup    *bool             `json:"updateCheckOnStartup" yaml:"updateCheckOnStartup"`
	StoragePath             string            `json:"storagePath" yaml:"storagePath"`
	UploadPath              string            `json:"uploadPath" yaml:"uploadPath"`
	MoveFiles               bool              `json:"moveFiles,omitempty" yaml:"-"`
	UploadsEnabled          bool              `json:"uploadsEnabled" yaml:"uploadsEnabled"`
	WebProtocol             string            `json:"webProtocol" yaml:"webProtocol"`
	ListenAddress           string            `json:"listenAddress" yaml:"listenAddress"`
	Port                    int               `json:"port" yaml:"port"`
	MaxTransfers            int               `json:"maxTransfers" yaml:"maxTransfers"`
	MaxTransferSeconds      int               `json:"maxTransferSeconds" yaml:"maxTransferSeconds"`
	TimeoutSeconds          int               `json:"timeoutSeconds" yaml:"timeoutSeconds"`
	Retries                 int               `json:"retries" yaml:"retries"`
	GlobalRateLimitMib      int               `json:"globalRateLimitMib" yaml:"globalRateLimitMib"`
	ConnectionRateLimitMib  int               `json:"connectionRateLimitMib" yaml:"connectionRateLimitMib"`
	AccessDefault           string            `json:"accessDefault" yaml:"accessDefault"`
	AccessRules             []tftp.AccessRule `json:"accessRules" yaml:"accessRules"`
	LegacyTestClientEnabled *bool             `json:"testClientEnabled,omitempty" yaml:"-"` // Read-only compatibility with pre-removal configurations.
	SyslogEnabled           bool              `json:"syslogEnabled" yaml:"syslogEnabled"`
	SyslogAddress           string            `json:"syslogAddress" yaml:"syslogAddress"`
	SyslogPort              int               `json:"syslogPort" yaml:"syslogPort"`
	SyslogProtocol          string            `json:"syslogProtocol" yaml:"syslogProtocol"`
	SyslogFacility          int               `json:"syslogFacility" yaml:"syslogFacility"`
	BackupEnabled           bool              `json:"backupEnabled" yaml:"backupEnabled"`
	BackupDirectory         string            `json:"backupDirectory" yaml:"backupDirectory"`
	BackupEncryptionEnabled *bool             `json:"backupEncryptionEnabled,omitempty" yaml:"backupEncryptionEnabled,omitempty"`
	BackupTime              string            `json:"backupTime" yaml:"backupTime"`
	BackupRetentionDays     int               `json:"backupRetentionDays" yaml:"backupRetentionDays"`
	BackupRetentionDaily    int               `json:"backupRetentionDaily" yaml:"backupRetentionDaily"`
	BackupRetentionWeekly   int               `json:"backupRetentionWeekly" yaml:"backupRetentionWeekly"`
	BackupRetentionMonthly  int               `json:"backupRetentionMonthly" yaml:"backupRetentionMonthly"`
	BackupRehearsalEnabled  bool              `json:"backupRehearsalEnabled" yaml:"backupRehearsalEnabled"`
	BackupRehearsalWeekday  int               `json:"backupRehearsalWeekday" yaml:"backupRehearsalWeekday"`
	BackupRehearsalTime     string            `json:"backupRehearsalTime" yaml:"backupRehearsalTime"`
	SFTPEnabled             bool              `json:"sftpEnabled" yaml:"sftpEnabled"`
	SFTPHost                string            `json:"sftpHost" yaml:"sftpHost"`
	SFTPPort                int               `json:"sftpPort" yaml:"sftpPort"`
	SFTPUsername            string            `json:"sftpUsername" yaml:"sftpUsername"`
	SFTPRemotePath          string            `json:"sftpRemotePath" yaml:"sftpRemotePath"`
	SFTPHostKeySHA256       string            `json:"sftpHostKeySHA256" yaml:"sftpHostKeySHA256"`
	SFTPTimeoutSeconds      int               `json:"sftpTimeoutSeconds" yaml:"sftpTimeoutSeconds"`
	SFTPKeyConfigured       bool              `json:"sftpKeyConfigured,omitempty" yaml:"-"`
	MountedBackupEnabled    bool              `json:"mountedBackupEnabled" yaml:"mountedBackupEnabled"`
	MountedBackupPath       string            `json:"mountedBackupPath" yaml:"mountedBackupPath"`
	MountedBackupSubdir     string            `json:"mountedBackupSubdirectory" yaml:"mountedBackupSubdirectory"`
	TimeCheckEnabled        bool              `json:"timeCheckEnabled" yaml:"timeCheckEnabled"`
	TimeServer              string            `json:"timeServer" yaml:"timeServer"`
	TimePort                int               `json:"timePort" yaml:"timePort"`
	MaxClockDriftSeconds    int               `json:"maxClockDriftSeconds" yaml:"maxClockDriftSeconds"`
	DiskWarningPercent      int               `json:"diskWarningPercent" yaml:"diskWarningPercent"`
	CertificateWarningDays  int               `json:"certificateWarningDays" yaml:"certificateWarningDays"`
}

func (configuration *Configuration) normalizeBackupAutomation() error {
	if configuration.UpdateCheckEnabled == nil {
		value := true
		configuration.UpdateCheckEnabled = &value
	}
	if configuration.UpdateCheckOnStartup == nil {
		value := true
		configuration.UpdateCheckOnStartup = &value
	}
	if configuration.UpdateCheckTime == "" {
		configuration.UpdateCheckTime = "00:00"
	}
	if err := configuration.UpdateSchedule().Validate(); err != nil {
		return err
	}
	if configuration.BackupEncryptionEnabled == nil {
		enabled := true
		configuration.BackupEncryptionEnabled = &enabled
	}
	configuration.BackupDirectory = strings.TrimSpace(configuration.BackupDirectory)
	if configuration.BackupDirectory == "" {
		configuration.BackupDirectory = "."
	}
	if strings.ContainsAny(configuration.BackupDirectory, "\r\n\x00\\") {
		return errors.New("backup directory contains invalid characters")
	}
	cleanBackupDirectory := path.Clean(configuration.BackupDirectory)
	if path.IsAbs(cleanBackupDirectory) || cleanBackupDirectory == ".." || strings.HasPrefix(cleanBackupDirectory, "../") {
		return errors.New("backup directory must be a relative path inside the backup volume")
	}
	configuration.BackupDirectory = cleanBackupDirectory
	if strings.TrimSpace(configuration.BackupTime) == "" {
		configuration.BackupTime = "02:00"
	}
	if _, err := time.Parse("15:04", configuration.BackupTime); err != nil {
		return errors.New("backup time must use HH:MM")
	}
	if configuration.BackupRetentionDays == 0 {
		configuration.BackupRetentionDays = 30
	}
	if configuration.BackupRetentionDays < 1 || configuration.BackupRetentionDays > 3650 {
		return errors.New("backup retention must be between 1 and 3650 days")
	}
	if configuration.BackupRetentionDaily == 0 {
		configuration.BackupRetentionDaily = 7
	}
	if configuration.BackupRetentionWeekly == 0 {
		configuration.BackupRetentionWeekly = 4
	}
	if configuration.BackupRetentionMonthly == 0 {
		configuration.BackupRetentionMonthly = 12
	}
	if configuration.BackupRetentionDaily < 1 || configuration.BackupRetentionDaily > 3650 ||
		configuration.BackupRetentionWeekly < 1 || configuration.BackupRetentionWeekly > 520 ||
		configuration.BackupRetentionMonthly < 1 || configuration.BackupRetentionMonthly > 120 {
		return errors.New("backup retention generations are outside the allowed range")
	}
	if configuration.BackupRehearsalWeekday == 0 {
		configuration.BackupRehearsalWeekday = 7
	}
	if configuration.BackupRehearsalWeekday < 1 || configuration.BackupRehearsalWeekday > 7 {
		return errors.New("backup rehearsal weekday must be between 1 and 7")
	}
	if strings.TrimSpace(configuration.BackupRehearsalTime) == "" {
		configuration.BackupRehearsalTime = "04:00"
	}
	if _, err := time.Parse("15:04", configuration.BackupRehearsalTime); err != nil {
		return errors.New("backup rehearsal time must use HH:MM")
	}
	configuration.SFTPHost = strings.TrimSpace(configuration.SFTPHost)
	configuration.SFTPUsername = strings.TrimSpace(configuration.SFTPUsername)
	configuration.SFTPRemotePath = strings.TrimSpace(configuration.SFTPRemotePath)
	configuration.SFTPHostKeySHA256 = strings.TrimSpace(configuration.SFTPHostKeySHA256)
	if configuration.SFTPPort == 0 {
		configuration.SFTPPort = 22
	}
	if configuration.SFTPTimeoutSeconds == 0 {
		configuration.SFTPTimeoutSeconds = 15
	}
	if configuration.SFTPRemotePath == "" {
		configuration.SFTPRemotePath = "."
	}
	if configuration.SFTPPort < 1 || configuration.SFTPPort > 65535 {
		return errors.New("SFTP port must be between 1 and 65535")
	}
	if configuration.SFTPTimeoutSeconds < 1 || configuration.SFTPTimeoutSeconds > 300 {
		return errors.New("SFTP timeout must be between 1 and 300 seconds")
	}
	if configuration.SFTPEnabled && (configuration.SFTPHost == "" || configuration.SFTPUsername == "" || configuration.SFTPHostKeySHA256 == "") {
		return errors.New("SFTP host, username, and host key fingerprint are required")
	}
	if configuration.SFTPHostKeySHA256 != "" && !strings.HasPrefix(configuration.SFTPHostKeySHA256, "SHA256:") {
		return errors.New("SFTP host key fingerprint must use SHA256 format")
	}
	configuration.MountedBackupPath = strings.TrimSpace(configuration.MountedBackupPath)
	configuration.MountedBackupSubdir = strings.TrimSpace(configuration.MountedBackupSubdir)
	if configuration.MountedBackupPath == "" {
		if runtime.GOOS == "windows" {
			configuration.MountedBackupPath = `C:\Helenatrix-External-Backups`
		} else {
			configuration.MountedBackupPath = "/app/external-backups"
		}
	}
	if configuration.MountedBackupSubdir == "" {
		configuration.MountedBackupSubdir = "."
	}
	if configuration.MountedBackupEnabled {
		if !filepath.IsAbs(configuration.MountedBackupPath) {
			return errors.New("mounted backup path must be absolute")
		}
		cleanSubdir := filepath.Clean(configuration.MountedBackupSubdir)
		if filepath.IsAbs(cleanSubdir) || cleanSubdir == ".." || strings.HasPrefix(cleanSubdir, ".."+string(filepath.Separator)) {
			return errors.New("mounted backup subdirectory must remain inside the target path")
		}
		configuration.MountedBackupSubdir = cleanSubdir
	}
	configuration.TimeServer = strings.TrimSpace(configuration.TimeServer)
	if configuration.TimePort == 0 {
		configuration.TimePort = 123
	}
	if configuration.MaxClockDriftSeconds == 0 {
		configuration.MaxClockDriftSeconds = 60
	}
	if configuration.DiskWarningPercent == 0 {
		configuration.DiskWarningPercent = 10
	}
	if configuration.CertificateWarningDays == 0 {
		configuration.CertificateWarningDays = 30
	}
	if configuration.TimeCheckEnabled && configuration.TimeServer == "" {
		return errors.New("time server is required when time monitoring is enabled")
	}
	if configuration.TimePort < 1 || configuration.TimePort > 65535 {
		return errors.New("time server port must be between 1 and 65535")
	}
	if configuration.MaxClockDriftSeconds < 1 || configuration.MaxClockDriftSeconds > 86400 {
		return errors.New("maximum clock drift must be between 1 and 86400 seconds")
	}
	if configuration.DiskWarningPercent < 1 || configuration.DiskWarningPercent > 99 {
		return errors.New("disk warning threshold must be between 1 and 99 percent")
	}
	if configuration.CertificateWarningDays < 1 || configuration.CertificateWarningDays > 3650 {
		return errors.New("certificate warning period must be between 1 and 3650 days")
	}
	return nil
}

func (configuration Configuration) UpdateSchedule() updatecheck.Schedule {
	return updatecheck.Schedule{
		Enabled:   configuration.UpdateCheckEnabled == nil || *configuration.UpdateCheckEnabled,
		Time:      configuration.UpdateCheckTime,
		OnStartup: configuration.UpdateCheckOnStartup == nil || *configuration.UpdateCheckOnStartup,
	}
}

func LoadBackupAutomation(path string) (Configuration, error) {
	configuration := Configuration{}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) || path == "" {
		_ = configuration.normalizeBackupAutomation()
		return configuration, nil
	}
	if err != nil {
		return Configuration{}, fmt.Errorf("open backup automation configuration: %w", err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&configuration); err != nil {
		return Configuration{}, fmt.Errorf("decode backup automation configuration: %w", err)
	}
	if err := configuration.normalizeBackupAutomation(); err != nil {
		return Configuration{}, fmt.Errorf("validate backup automation configuration: %w", err)
	}
	return configuration, nil
}

func configurationFromState(runtime tftp.RuntimeConfig, syslogConfig remotesyslog.Config, storagePath, uploadPath, webProtocol string) (Configuration, error) {
	configuration, err := configurationFromRuntime(runtime)
	if err != nil {
		return Configuration{}, err
	}
	configuration.SyslogEnabled = syslogConfig.Enabled
	configuration.SyslogAddress = syslogConfig.Address
	configuration.SyslogPort = syslogConfig.Port
	configuration.SyslogProtocol = syslogConfig.Protocol
	configuration.SyslogFacility = syslogConfig.Facility
	configuration.StoragePath = storagePath
	configuration.UploadPath = uploadPath
	configuration.WebProtocol = webProtocol
	return configuration, nil
}

func normalizeWebProtocol(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "http", nil
	}
	if value != "http" && value != "https" {
		return "", errors.New("web protocol must be http or https")
	}
	return value, nil
}

const mebibyte int64 = 1 << 20

func configurationFromRuntime(runtime tftp.RuntimeConfig) (Configuration, error) {
	host, portValue, err := net.SplitHostPort(runtime.Address)
	if err != nil {
		return Configuration{}, fmt.Errorf("split TFTP listen address: %w", err)
	}
	port, err := strconv.Atoi(portValue)
	if err != nil {
		return Configuration{}, fmt.Errorf("invalid TFTP port: %w", err)
	}
	if host == "" {
		host = "0.0.0.0"
	}
	return Configuration{
		ListenAddress:          host,
		Port:                   port,
		MaxTransfers:           runtime.MaxTransfers,
		MaxTransferSeconds:     int(runtime.MaxTransferDuration / time.Second),
		TimeoutSeconds:         int(runtime.Timeout / time.Second),
		Retries:                runtime.Retries,
		GlobalRateLimitMib:     int(runtime.GlobalRateLimit / mebibyte),
		ConnectionRateLimitMib: int(runtime.ConnectionRateLimit / mebibyte),
		UploadsEnabled:         runtime.UploadsEnabled,
		AccessDefault:          runtime.AccessDefault,
		AccessRules:            append([]tftp.AccessRule{}, runtime.AccessRules...),
	}, nil
}

func (configuration Configuration) runtimeConfig() (tftp.RuntimeConfig, error) {
	host := strings.TrimSpace(configuration.ListenAddress)
	if host == "" {
		return tftp.RuntimeConfig{}, errors.New("listen address is required")
	}
	if net.ParseIP(host) == nil && !strings.EqualFold(host, "localhost") {
		return tftp.RuntimeConfig{}, errors.New("listen address must be an IP address or localhost")
	}
	if configuration.Port < 1 || configuration.Port > 65535 {
		return tftp.RuntimeConfig{}, errors.New("port must be between 1 and 65535")
	}
	if configuration.MaxTransfers < 1 || configuration.MaxTransfers > 1000 {
		return tftp.RuntimeConfig{}, errors.New("maximum transfers must be between 1 and 1000")
	}
	if configuration.MaxTransferSeconds < 0 || configuration.MaxTransferSeconds > 86400 {
		return tftp.RuntimeConfig{}, errors.New("maximum transfer duration must be between 0 and 86400 seconds")
	}
	if configuration.TimeoutSeconds < 1 || configuration.TimeoutSeconds > 255 {
		return tftp.RuntimeConfig{}, errors.New("timeout must be between 1 and 255 seconds")
	}
	if configuration.Retries < 1 || configuration.Retries > 20 {
		return tftp.RuntimeConfig{}, errors.New("retries must be between 1 and 20")
	}
	if configuration.GlobalRateLimitMib < 0 || configuration.GlobalRateLimitMib > 10240 {
		return tftp.RuntimeConfig{}, errors.New("global rate limit must be between 0 and 10240 MiB/s")
	}
	if configuration.ConnectionRateLimitMib < 0 || configuration.ConnectionRateLimitMib > 10240 {
		return tftp.RuntimeConfig{}, errors.New("connection rate limit must be between 0 and 10240 MiB/s")
	}
	accessDefault, accessRules, err := tftp.NormalizeAccessPolicy(configuration.AccessDefault, configuration.AccessRules)
	if err != nil {
		return tftp.RuntimeConfig{}, err
	}
	return tftp.RuntimeConfig{
		Address: net.JoinHostPort(host, strconv.Itoa(configuration.Port)), Timeout: time.Duration(configuration.TimeoutSeconds) * time.Second,
		Retries: configuration.Retries, MaxTransfers: configuration.MaxTransfers,
		MaxTransferDuration: time.Duration(configuration.MaxTransferSeconds) * time.Second,
		GlobalRateLimit:     int64(configuration.GlobalRateLimitMib) * mebibyte,
		ConnectionRateLimit: int64(configuration.ConnectionRateLimitMib) * mebibyte,
		UploadsEnabled:      configuration.UploadsEnabled,
		AccessDefault:       accessDefault,
		AccessRules:         accessRules,
	}, nil
}

func (configuration Configuration) syslogConfig() (remotesyslog.Config, error) {
	if configuration.SyslogPort == 0 {
		configuration.SyslogPort = 514
	}
	if strings.TrimSpace(configuration.SyslogProtocol) == "" {
		configuration.SyslogProtocol = "udp"
	}
	if configuration.SyslogFacility == 0 {
		configuration.SyslogFacility = 16
	}
	config := remotesyslog.Config{
		Enabled: configuration.SyslogEnabled, Address: strings.TrimSpace(configuration.SyslogAddress),
		Port: configuration.SyslogPort, Protocol: configuration.SyslogProtocol, Facility: configuration.SyslogFacility,
	}
	if err := remotesyslog.Validate(config); err != nil {
		return remotesyslog.Config{}, err
	}
	return config, nil
}

func LoadConfiguration(path string, fallback tftp.RuntimeConfig) (tftp.RuntimeConfig, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return fallback, nil
	}
	if err != nil {
		return tftp.RuntimeConfig{}, fmt.Errorf("open TFTP configuration: %w", err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var configuration Configuration
	if err := decoder.Decode(&configuration); err != nil {
		return tftp.RuntimeConfig{}, fmt.Errorf("decode TFTP configuration: %w", err)
	}
	runtime, err := configuration.runtimeConfig()
	if err != nil {
		return tftp.RuntimeConfig{}, fmt.Errorf("validate TFTP configuration: %w", err)
	}
	return runtime, nil
}

func LoadSyslogConfiguration(path string) (remotesyslog.Config, error) {
	fallback := remotesyslog.Config{Port: 514, Protocol: "udp", Facility: 16}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return fallback, nil
	}
	if err != nil {
		return remotesyslog.Config{}, fmt.Errorf("open syslog configuration: %w", err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var configuration Configuration
	if err := decoder.Decode(&configuration); err != nil {
		return remotesyslog.Config{}, fmt.Errorf("decode syslog configuration: %w", err)
	}
	config, err := configuration.syslogConfig()
	if err != nil {
		return remotesyslog.Config{}, fmt.Errorf("validate syslog configuration: %w", err)
	}
	return config, nil
}

func LoadStoragePath(path string, fallback string) (string, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return fallback, nil
	}
	if err != nil {
		return "", fmt.Errorf("open storage configuration: %w", err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var configuration Configuration
	if err := decoder.Decode(&configuration); err != nil {
		return "", fmt.Errorf("decode storage configuration: %w", err)
	}
	if strings.TrimSpace(configuration.StoragePath) == "" {
		return fallback, nil
	}
	return configuration.StoragePath, nil
}

func LoadUploadPath(path string, fallback string) (string, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return fallback, nil
	}
	if err != nil {
		return "", fmt.Errorf("open upload path configuration: %w", err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var configuration Configuration
	if err := decoder.Decode(&configuration); err != nil {
		return "", fmt.Errorf("decode upload path configuration: %w", err)
	}
	if strings.TrimSpace(configuration.UploadPath) == "" {
		return fallback, nil
	}
	return configuration.UploadPath, nil
}

func LoadWebProtocol(path string) (string, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return "http", nil
	}
	if err != nil {
		return "", fmt.Errorf("open web protocol configuration: %w", err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var configuration Configuration
	if err := decoder.Decode(&configuration); err != nil {
		return "", fmt.Errorf("decode web protocol configuration: %w", err)
	}
	protocol, err := normalizeWebProtocol(configuration.WebProtocol)
	if err != nil {
		return "", fmt.Errorf("validate web protocol configuration: %w", err)
	}
	return protocol, nil
}

func saveConfiguration(path string, configuration Configuration) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create configuration directory: %w", err)
	}
	data, err := json.MarshalIndent(configuration, "", "  ")
	if err != nil {
		return fmt.Errorf("encode TFTP configuration: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write TFTP configuration: %w", err)
	}
	return nil
}
