package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"helenatrix/internal/tftp"
)

func TestLoadConfigurationAcceptsRemovedTestClientSetting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "helenatrix.json")
	data := []byte(`{"listenAddress":"127.0.0.1","port":69,"maxTransfers":10,"timeoutSeconds":3,"retries":5,"testClientEnabled":true}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfiguration(path, tftp.RuntimeConfig{}); err != nil {
		t.Fatalf("legacy test-client setting must be ignored during upgrade: %v", err)
	}
}

func TestNormalizeBackupAutomationDefaults(t *testing.T) {
	configuration := Configuration{}
	if err := configuration.normalizeBackupAutomation(); err != nil {
		t.Fatal(err)
	}
	if configuration.BackupEncryptionEnabled == nil || !*configuration.BackupEncryptionEnabled || configuration.BackupDirectory != "." || configuration.BackupTime != "02:00" || configuration.BackupRetentionDays != 30 || configuration.BackupRetentionDaily != 7 || configuration.BackupRetentionWeekly != 4 || configuration.BackupRetentionMonthly != 12 || configuration.BackupRehearsalWeekday != 7 || configuration.BackupRehearsalTime != "04:00" {
		t.Fatalf("unexpected defaults: %+v", configuration)
	}
}

func TestBackupScheduleEndpointUsesSafeLineFormat(t *testing.T) {
	api, _ := newTestAPI(t)
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/config/backup-schedule", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	for _, expected := range []string{"backup_enabled=false", "backup_directory=.", "backup_encryption_enabled=true", "backup_time=02:00", "backup_retention_days=30", "backup_retention_daily=7", "backup_retention_weekly=4", "backup_retention_monthly=12", "rehearsal_weekday=7", "rehearsal_time=04:00", "sftp_enabled=false", "mounted_backup_enabled=false"} {
		if !strings.Contains(response.Body.String(), expected+"\n") {
			t.Fatalf("missing %q in %q", expected, response.Body.String())
		}
	}
}

func TestMountedBackupTestRequiresEnabledTarget(t *testing.T) {
	api, _ := newTestAPI(t)
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/backups/mounted/test", nil))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestNormalizeBackupAutomationRejectsInvalidValues(t *testing.T) {
	tests := []Configuration{
		{BackupDirectory: "../outside", BackupTime: "02:00", BackupRetentionDays: 30, BackupRehearsalWeekday: 7, BackupRehearsalTime: "04:00"},
		{BackupDirectory: "/absolute", BackupTime: "02:00", BackupRetentionDays: 30, BackupRehearsalWeekday: 7, BackupRehearsalTime: "04:00"},
		{BackupTime: "25:00", BackupRetentionDays: 30, BackupRehearsalWeekday: 7, BackupRehearsalTime: "04:00"},
		{BackupTime: "02:00", BackupRetentionDays: 3651, BackupRehearsalWeekday: 7, BackupRehearsalTime: "04:00"},
		{BackupTime: "02:00", BackupRetentionDays: 30, BackupRetentionDaily: 3651, BackupRehearsalWeekday: 7, BackupRehearsalTime: "04:00"},
		{BackupTime: "02:00", BackupRetentionDays: 30, BackupRehearsalWeekday: 8, BackupRehearsalTime: "04:00"},
		{BackupTime: "02:00", BackupRetentionDays: 30, BackupRehearsalWeekday: 7, BackupRehearsalTime: "invalid"},
		{BackupTime: "02:00", BackupRetentionDays: 30, BackupRehearsalWeekday: 7, BackupRehearsalTime: "04:00", SFTPEnabled: true, SFTPHost: "backup.example", SFTPPort: 22, SFTPUsername: "backup", SFTPHostKeySHA256: "MD5:invalid", SFTPTimeoutSeconds: 15},
		{BackupTime: "02:00", BackupRetentionDays: 30, BackupRehearsalWeekday: 7, BackupRehearsalTime: "04:00", MountedBackupEnabled: true, MountedBackupPath: "relative", MountedBackupSubdir: "."},
	}
	for _, configuration := range tests {
		if err := configuration.normalizeBackupAutomation(); err == nil {
			t.Fatalf("expected invalid configuration: %+v", configuration)
		}
	}
}
