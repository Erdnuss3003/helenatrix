package ftpserver

import (
	"path/filepath"
	"testing"
)

func TestConfigDefaultsRequireFTPS(t *testing.T) {
	c := DefaultConfig()
	c.CertificatePath = filepath.Join(t.TempDir(), "server.crt")
	c.PrivateKeyPath = filepath.Join(t.TempDir(), "server.key")
	normalized, err := c.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if normalized.TLSMode != TLSRequired || normalized.Port != 21 {
		t.Fatalf("unexpected defaults: %+v", normalized)
	}
}

func TestConfigRejectsUnsafeRanges(t *testing.T) {
	c := DefaultConfig()
	c.TLSMode = TLSDisabled
	c.Port = 50000
	if _, err := c.Normalize(); err == nil {
		t.Fatal("expected overlapping control and passive ports to fail")
	}
}

func TestSaveConfigCanReplaceExistingFileOnWindows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ftp.json")
	config := DefaultConfig()
	config.TLSMode = TLSDisabled
	if err := SaveConfig(path, config); err != nil {
		t.Fatal(err)
	}
	config.MaxConnections = 77
	if err := SaveConfig(path, config); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.MaxConnections != 77 {
		t.Fatalf("maximum connections = %d", loaded.MaxConnections)
	}
}
