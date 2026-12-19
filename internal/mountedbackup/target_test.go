package mountedbackup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMountedBackupTargetAndUpload(t *testing.T) {
	root := t.TempDir()
	config := Config{Path: root, Subdirectory: filepath.Join("site-a", "daily")}
	status, err := Test(config)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Writable || status.FreeBytes == 0 {
		t.Fatalf("unexpected status: %+v", status)
	}
	source := filepath.Join(t.TempDir(), "helenatrix-20260819-120000.tar.gz")
	want := []byte("mounted backup test")
	if err := os.WriteFile(source, want, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Upload(config, source); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "site-a", "daily", filepath.Base(source))
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("copied data=%q", got)
	}
	if err := Upload(config, source); err == nil {
		t.Fatal("expected existing backup to be rejected")
	}
}

func TestMountedBackupRejectsUnsafePaths(t *testing.T) {
	for _, config := range []Config{{Path: "relative", Subdirectory: "."}, {Path: t.TempDir(), Subdirectory: "../escape"}} {
		if err := config.Normalize(); err == nil {
			t.Fatalf("expected invalid config: %+v", config)
		}
	}
}
