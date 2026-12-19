package tftp

import (
	"errors"
	"testing"
	"time"
)

func TestTransferRegistryLifecycle(t *testing.T) {
	registry := NewTransferRegistry(10)
	events, unsubscribe := registry.Subscribe()
	defer unsubscribe()

	id := registry.Start("127.0.0.1:1234", "image.bin", 100)
	registry.Progress(id, 50)
	active := registry.Snapshot(true)
	if len(active) != 1 || active[0].TransferredBytes != 50 || active[0].Progress != 50 || active[0].Protocol != "tftp" {
		t.Fatalf("unexpected active transfer: %+v", active)
	}
	registry.Finish(id, nil)

	all := registry.Snapshot(false)
	if len(all) != 1 || all[0].Status != "completed" || all[0].Progress != 100 {
		t.Fatalf("unexpected history: %+v", all)
	}
	activeCount, completed, failed := registry.Counts()
	if activeCount != 0 || completed != 1 || failed != 0 {
		t.Fatalf("unexpected counts: %d %d %d", activeCount, completed, failed)
	}

	select {
	case event := <-events:
		if event.Type != "started" {
			t.Fatalf("first event was %q", event.Type)
		}
	case <-time.After(time.Second):
		t.Fatal("expected transfer event")
	}
}

func TestTransferRegistryExternalProtocolLifecycle(t *testing.T) {
	registry := NewTransferRegistry(10)
	started := time.Now().UTC().Add(-time.Second)
	registry.StartWithID("ftp-42", "alice@192.0.2.10:1234", "/firmware.bin", -1, "upload", "ftp", started)
	active := registry.Snapshot(true)
	if len(active) != 1 || active[0].ID != "ftp-42" || active[0].Protocol != "ftp" || active[0].Direction != "upload" {
		t.Fatalf("unexpected external transfer: %+v", active)
	}
	registry.Progress("ftp-42", 4096)
	registry.Finish("ftp-42", nil)
	history := registry.Snapshot(false)
	if len(history) != 1 || history[0].TransferredBytes != 4096 || history[0].Size != 4096 || history[0].Status != "completed" {
		t.Fatalf("unexpected external history: %+v", history)
	}
}

func TestTransferRegistryFailureAndHistoryLimit(t *testing.T) {
	registry := NewTransferRegistry(2)
	for i := 0; i < 3; i++ {
		id := registry.Start("client", "file", 10)
		registry.Progress(id, 5)
		registry.Finish(id, errors.New("network failure"))
	}
	history := registry.Snapshot(false)
	if len(history) != 2 {
		t.Fatalf("history length = %d, want 2", len(history))
	}
	if history[0].Status != "failed" || history[0].Error != "network failure" {
		t.Fatalf("unexpected failed transfer: %+v", history[0])
	}
}

func TestTransferRegistryUploadWithInitiallyUnknownSize(t *testing.T) {
	registry := NewTransferRegistry(10)
	id := registry.StartDirection("127.0.0.1:1234", "incoming.bin", -1, "upload")
	registry.Progress(id, 2048)

	active := registry.Snapshot(true)
	if len(active) != 1 || active[0].Direction != "upload" || active[0].Progress != 0 {
		t.Fatalf("unexpected active upload: %+v", active)
	}

	registry.Finish(id, nil)
	history := registry.Snapshot(false)
	if len(history) != 1 || history[0].Size != 2048 || history[0].Progress != 100 {
		t.Fatalf("unexpected completed upload: %+v", history)
	}
}
