package api

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpdateScheduleConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	configuration, err := LoadBackupAutomation(path)
	if err != nil || !configuration.UpdateSchedule().Enabled || configuration.UpdateCheckTime != "00:00" || !configuration.UpdateSchedule().OnStartup {
		t.Fatalf("invalid defaults: %+v, %v", configuration, err)
	}
	disabled := false
	configuration.UpdateCheckEnabled = &disabled
	configuration.UpdateCheckOnStartup = &disabled
	configuration.UpdateCheckTime = "19:35"
	if err := saveConfiguration(path, configuration); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadBackupAutomation(path)
	if err != nil || reloaded.UpdateSchedule() != configuration.UpdateSchedule() {
		t.Fatalf("schedule did not persist: %+v, %v", reloaded.UpdateSchedule(), err)
	}
	for _, clock := range []string{"24:00", "12:60", "9:30", "invalid"} {
		if err := os.WriteFile(path, []byte(`{"updateCheckTime":"`+clock+`"}`), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadBackupAutomation(path); err == nil {
			t.Fatalf("accepted invalid time %q", clock)
		}
	}
}
