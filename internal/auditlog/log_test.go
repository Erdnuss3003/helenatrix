package auditlog

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPersistentAuditLogAndRetention(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	log, err := Open(path, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"one", "two", "three"} {
		if err := log.Append(Entry{Action: action}); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := Open(path, 2)
	if err != nil {
		t.Fatal(err)
	}
	entries := reopened.Recent(10)
	if len(entries) != 2 || entries[0].Action != "three" || entries[1].Action != "two" {
		t.Fatalf("unexpected entries: %+v", entries)
	}
}

func TestAuditLogRejectsOversizedEntries(t *testing.T) {
	log, err := Open(filepath.Join(t.TempDir(), "audit.jsonl"), 10)
	if err != nil {
		t.Fatal(err)
	}
	err = log.Append(Entry{Action: "large", Target: strings.Repeat("x", maxEntryBytes)})
	if err == nil {
		t.Fatal("oversized audit entry was accepted")
	}
}

func TestAuditLogEnforcesByteLimit(t *testing.T) {
	log, err := Open(filepath.Join(t.TempDir(), "audit.jsonl"), 100)
	if err != nil {
		t.Fatal(err)
	}
	log.byteLimit = 1024
	for index := 0; index < 20; index++ {
		if err := log.Append(Entry{Action: "entry", Target: strings.Repeat("x", 200)}); err != nil {
			t.Fatal(err)
		}
	}
	if encodedSize(log.entries) > log.byteLimit {
		t.Fatalf("audit log remains above byte limit: %d", encodedSize(log.entries))
	}
}
