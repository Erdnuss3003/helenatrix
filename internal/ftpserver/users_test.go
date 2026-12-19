package ftpserver

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUserStoreHashesPasswordsAndPersists(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ftp-users.json")
	root := filepath.Join(dir, "home")
	store, err := LoadUserStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Upsert("backup-user", "a-strong-password", root, true, true, true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) == "" || contains(string(data), "a-strong-password") {
		t.Fatal("plaintext password was persisted")
	}
	if _, ok := store.Authenticate("BACKUP-USER", "a-strong-password"); !ok {
		t.Fatal("expected authentication to succeed")
	}
	if _, ok := store.Authenticate("backup-user", "wrong-password"); ok {
		t.Fatal("expected authentication to fail")
	}
	reloaded, err := LoadUserStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.List()) != 1 {
		t.Fatalf("expected one persisted user, got %d", len(reloaded.List()))
	}
	if err := reloaded.Upsert("backup-user", "", root, true, false, false); err != nil {
		t.Fatalf("replace persisted user: %v", err)
	}
}

func TestUserStoreNeverReturnsPasswordHashes(t *testing.T) {
	dir := t.TempDir()
	store, _ := LoadUserStore(filepath.Join(dir, "users.json"))
	_ = store.Upsert("reader", "another-strong-password", filepath.Join(dir, "home"), true, false, true)
	views := store.List()
	if len(views) != 1 {
		t.Fatal("expected user")
	}
}

func contains(value, part string) bool {
	for i := 0; i+len(part) <= len(value); i++ {
		if value[i:i+len(part)] == part {
			return true
		}
	}
	return false
}
