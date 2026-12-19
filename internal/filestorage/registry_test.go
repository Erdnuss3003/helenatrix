package filestorage

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestMigrationResolutionAndFirstMatchACL(t *testing.T) {
	base := t.TempDir()
	download := filepath.Join(base, "download")
	upload := filepath.Join(base, "upload")
	r, err := Load(filepath.Join(base, "config", "storages.json"), download, upload)
	if err != nil {
		t.Fatal(err)
	}
	path, id, err := r.ResolveRequest("tftp-download", "tftp-upload/incoming/file.bin", true)
	if err != nil {
		t.Fatal(err)
	}
	if id != "tftp-upload" || path != filepath.Join(upload, "incoming", "file.bin") {
		t.Fatalf("unexpected resolution %q %q", id, path)
	}
	d, stores, _ := r.Snapshot()
	if d != "deny" || len(stores) != 2 {
		t.Fatalf("migration mismatch")
	}
	rules := []Rule{{ID: "deny-sftp", Name: "Block SFTP", Network: "203.0.113.0/24", StorageID: "tftp-upload", Protocol: "sftp", Operation: "upload", Action: "deny", Priority: 10, Enabled: true}, {ID: "allow-rest", Name: "Allow", Network: "0.0.0.0/0", StorageID: "*", Protocol: "*", Operation: "*", Action: "allow", Priority: 20, Enabled: true}}
	if err = r.Replace("deny", stores, rules); err != nil {
		t.Fatal(err)
	}
	if r.Allowed("203.0.113.3:2222", "tftp-upload", "sftp", "upload") {
		t.Fatal("specific deny did not win")
	}
	if !r.Allowed("192.0.2.1", "tftp-download", "tftp", "download") {
		t.Fatal("fallback allow rule did not match")
	}
	if _, err = os.Stat(filepath.Join(base, "config", "storages.json")); err != nil {
		t.Fatal(err)
	}
}

func TestTFTPStorageSelectionUsesFirstMatchingRuleAndDeniesByDefault(t *testing.T) {
	base := t.TempDir()
	r, err := Load(filepath.Join(base, "storages.json"), filepath.Join(base, "download"), filepath.Join(base, "upload"))
	if err != nil {
		t.Fatal(err)
	}
	_, stores, _ := r.Snapshot()
	rules := []Rule{
		{ID: "host", Name: "Specific host", Network: "203.0.113.250/32", StorageID: "tftp-upload", Protocol: "tftp", Operation: "download", Action: "allow", Priority: 10, Enabled: true},
		{ID: "subnet", Name: "Subnet", Network: "203.0.113.0/24", StorageID: "tftp-download", Protocol: "tftp", Operation: "download", Action: "allow", Priority: 20, Enabled: true},
	}
	if err = r.Replace("allow", stores, rules); err != nil {
		t.Fatal(err)
	}
	if storage, ok := r.SelectStorage("203.0.113.250", "", "tftp-download", "tftp", "download"); !ok || storage != "tftp-upload" {
		t.Fatalf("specific first match selected %q, allowed=%v", storage, ok)
	}
	if storage, ok := r.SelectStorage("203.0.113.42", "", "tftp-upload", "tftp", "download"); !ok || storage != "tftp-download" {
		t.Fatalf("subnet match selected %q, allowed=%v", storage, ok)
	}
	if _, ok := r.SelectStorage("192.0.2.10", "", "tftp-download", "tftp", "download"); ok {
		t.Fatal("request without matching rule was allowed")
	}
	defaultAction, _, _ := r.Snapshot()
	if defaultAction != "deny" {
		t.Fatalf("default action can no longer be changed: %q", defaultAction)
	}
}

func TestRejectTraversalAndUnknownReference(t *testing.T) {
	base := t.TempDir()
	r, err := Load(filepath.Join(base, "storages.json"), filepath.Join(base, "d"), filepath.Join(base, "u"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.Resolve("tftp-download", "../secret", false); err == nil {
		t.Fatal("traversal accepted")
	}
	_, stores, _ := r.Snapshot()
	err = r.Replace("allow", stores, []Rule{{ID: "bad", Name: "Bad", Network: "127.0.0.1", StorageID: "missing", Protocol: "tftp", Operation: "download", Action: "allow", Enabled: true}})
	if err == nil {
		t.Fatal("unknown storage accepted")
	}
}

func TestWritePolicyEnforcesOverwriteAndQuota(t *testing.T) {
	base := t.TempDir()
	download := filepath.Join(base, "d")
	r, err := Load(filepath.Join(base, "storages.json"), download, filepath.Join(base, "u"))
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(download, "file.bin")
	if err = os.WriteFile(target, []byte("1234"), 0600); err != nil {
		t.Fatal(err)
	}
	d, stores, rules := r.Snapshot()
	for i := range stores {
		if stores[i].ID == "tftp-download" {
			stores[i].QuotaBytes = 5
			stores[i].AllowOverwrite = false
		}
	}
	if err = r.Replace(d, stores, rules); err != nil {
		t.Fatal(err)
	}
	if r.CanStore("tftp-download", target, 1) {
		t.Fatal("overwrite was accepted")
	}
	for i := range stores {
		if stores[i].ID == "tftp-download" {
			stores[i].AllowOverwrite = true
		}
	}
	if err = r.Replace(d, stores, rules); err != nil {
		t.Fatal(err)
	}
	if !r.CanStore("tftp-download", target, 5) {
		t.Fatal("replacement within quota rejected")
	}
	if r.CanStore("tftp-download", target, 6) {
		t.Fatal("quota overflow accepted")
	}
}

func TestReadOnlyStorageDisablesOverwrite(t *testing.T) {
	base := t.TempDir()
	r, err := Load(filepath.Join(base, "storages.json"), filepath.Join(base, "d"), filepath.Join(base, "u"))
	if err != nil {
		t.Fatal(err)
	}
	d, stores, rules := r.Snapshot()
	for i := range stores {
		if stores[i].ID == "tftp-download" {
			stores[i].ReadOnly = true
			stores[i].AllowOverwrite = true
		}
	}
	if err = r.Replace(d, stores, rules); err != nil {
		t.Fatal(err)
	}
	_, stored, _ := r.Snapshot()
	for _, storage := range stored {
		if storage.ID == "tftp-download" && storage.AllowOverwrite {
			t.Fatal("read-only storage retained contradictory overwrite permission")
		}
	}
	if r.CanStore("tftp-download", filepath.Join(base, "d", "file.bin"), 1) {
		t.Fatal("write to read-only storage was accepted")
	}
}

func TestRuleSupportsMultipleOperationsAndMigratesLegacyValues(t *testing.T) {
	base := t.TempDir()
	r, err := Load(filepath.Join(base, "storages.json"), filepath.Join(base, "downloads"), filepath.Join(base, "uploads"))
	if err != nil {
		t.Fatal(err)
	}
	_, stores, _ := r.Snapshot()
	rules := []Rule{
		{ID: "multi", Name: "Multiple permissions", Network: "192.0.2.0/24", StorageID: "tftp-download", Protocol: "tftp", Operations: []string{"upload", "download", "download"}, Action: "allow", Priority: 10, Enabled: true},
		{ID: "legacy", Name: "Legacy both", Network: "198.51.100.0/24", StorageID: "tftp-upload", Protocol: "tftp", Operation: "both", Action: "allow", Priority: 20, Enabled: true},
	}
	if err := r.Replace("deny", stores, rules); err != nil {
		t.Fatal(err)
	}
	if !r.Allowed("192.0.2.10", "tftp-download", "tftp", "download") || !r.Allowed("192.0.2.10", "tftp-download", "tftp", "upload") {
		t.Fatal("multi-operation rule did not allow download and upload")
	}
	if r.Allowed("192.0.2.10", "tftp-download", "tftp", "list") {
		t.Fatal("multi-operation rule unexpectedly allowed list")
	}
	_, _, saved := r.Snapshot()
	if saved[0].Operation != "" || len(saved[0].Operations) != 2 || saved[0].Operations[0] != "download" || saved[0].Operations[1] != "upload" {
		t.Fatalf("operations were not canonicalized: %+v", saved[0])
	}
	if saved[1].Operation != "" || len(saved[1].Operations) != 2 {
		t.Fatalf("legacy both value was not migrated: %+v", saved[1])
	}

	invalid := append([]Rule(nil), saved...)
	invalid[0].Operations = []string{}
	if err := r.Replace("deny", stores, invalid); err == nil {
		t.Fatal("empty permissions should be rejected")
	}
}

func TestResolveRejectsSymlinkEscape(t *testing.T) {
	base := t.TempDir()
	download := filepath.Join(base, "d")
	r, err := Load(filepath.Join(base, "storages.json"), download, filepath.Join(base, "u"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(t.TempDir(), filepath.Join(download, "escape")); err != nil {
		t.Skip(err)
	}
	if _, err = r.Resolve("tftp-download", "escape/secret", false); err == nil {
		t.Fatal("symlink escape accepted")
	}
}

func TestRestrictedRegistryRejectsPathOutsideMounts(t *testing.T) {
	base := t.TempDir()
	download := filepath.Join(base, "d")
	upload := filepath.Join(base, "u")
	r, err := LoadRestricted(filepath.Join(base, "storages.json"), download, upload, []string{filepath.Join(base, "external")})
	if err != nil {
		t.Fatal(err)
	}
	d, stores, rules := r.Snapshot()
	stores = append(storagesWithoutUsage(stores), Storage{ID: "secret", Name: "Secret", Path: filepath.Join(base, "config"), Enabled: true})
	if err = r.Replace(d, stores, rules); err == nil {
		t.Fatal("path outside allowed roots was accepted")
	}
}

func TestCrossProtocolACLMatrixDefaultDenyAndFirstMatch(t *testing.T) {
	base := t.TempDir()
	r, err := Load(filepath.Join(base, "storages.json"), filepath.Join(base, "d"), filepath.Join(base, "u"))
	if err != nil {
		t.Fatal(err)
	}
	_, stores, _ := r.Snapshot()
	rules := []Rule{
		{ID: "specific-deny", Name: "Specific deny", Network: "192.0.2.10/32", StorageID: "tftp-download", Protocol: "*", Operations: []string{"download", "upload", "list", "modify"}, Action: "deny", Priority: 10, Enabled: true},
		{ID: "network-allow", Name: "Network allow", Network: "192.0.2.0/24", StorageID: "tftp-download", Protocol: "*", Operations: []string{"download", "upload", "list", "modify"}, Action: "allow", Priority: 20, Enabled: true},
	}
	if err := r.Replace("deny", stores, rules); err != nil {
		t.Fatal(err)
	}
	for _, protocol := range []string{"tftp", "ftp", "ftps", "sftp"} {
		for _, operation := range []string{"download", "upload", "list", "modify"} {
			if r.Allowed("192.0.2.10", "tftp-download", protocol, operation) {
				t.Fatalf("%s/%s ignored first deny", protocol, operation)
			}
			if !r.Allowed("192.0.2.11", "tftp-download", protocol, operation) {
				t.Fatalf("%s/%s did not match allow", protocol, operation)
			}
			if r.Allowed("198.51.100.1", "tftp-download", protocol, operation) {
				t.Fatalf("%s/%s bypassed default deny", protocol, operation)
			}
		}
	}
}

func TestConcurrentAtomicCommitsCannotExceedQuota(t *testing.T) {
	base := t.TempDir()
	download := filepath.Join(base, "d")
	r, err := Load(filepath.Join(base, "storages.json"), download, filepath.Join(base, "u"))
	if err != nil {
		t.Fatal(err)
	}
	d, stores, rules := r.Snapshot()
	for i := range stores {
		if stores[i].ID == "tftp-download" {
			stores[i].QuotaBytes = 5
			stores[i].AllowOverwrite = false
		}
	}
	if err := r.Replace(d, stores, rules); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wait sync.WaitGroup
	for _, name := range []string{"one.bin", "two.bin"} {
		wait.Add(1)
		go func(name string) {
			defer wait.Done()
			<-start
			target := filepath.Join(download, name)
			results <- r.CommitStore("tftp-download", target, 4, func() error { return os.WriteFile(target, []byte("1234"), 0600) })
		}(name)
	}
	close(start)
	wait.Wait()
	close(results)
	succeeded := 0
	for err := range results {
		if err == nil {
			succeeded++
		}
	}
	if succeeded != 1 {
		t.Fatalf("atomic quota admitted %d writes; want 1", succeeded)
	}
	if size := directorySize(download); size != 4 {
		t.Fatalf("stored size=%d, want 4", size)
	}
}

func TestFilenameAndFileSizeBoundaries(t *testing.T) {
	base := t.TempDir()
	download := filepath.Join(base, "download")
	r, err := Load(filepath.Join(base, "storages.json"), download, filepath.Join(base, "upload"))
	if err != nil {
		t.Fatal(err)
	}

	filenames := []string{
		"Überblick Größe 2026.txt",
		"release (final) + build_01 @ lab.bin",
		strings.Repeat("a", 220) + ".bin",
	}
	for _, name := range filenames {
		t.Run(name, func(t *testing.T) {
			target, err := r.Resolve("tftp-download", name, true)
			if err != nil {
				t.Fatal(err)
			}
			if filepath.Base(target) != name {
				t.Fatalf("filename changed: got %q want %q", filepath.Base(target), name)
			}
		})
	}

	empty := filepath.Join(download, "leer.bin")
	if err := r.CommitStore("tftp-download", empty, 0, func() error { return os.WriteFile(empty, nil, 0600) }); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(empty); err != nil || info.Size() != 0 {
		t.Fatalf("empty file mismatch: size=%v err=%v", func() int64 {
			if info != nil {
				return info.Size()
			}
			return -1
		}(), err)
	}

	const largeSize = int64(256 << 20)
	large := filepath.Join(download, "gross-256MiB.bin")
	if err := r.CommitStore("tftp-download", large, largeSize, func() error {
		file, err := os.OpenFile(large, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
		if err != nil {
			return err
		}
		defer file.Close()
		return file.Truncate(largeSize)
	}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(large); err != nil || info.Size() != largeSize {
		t.Fatalf("large file mismatch: size=%v err=%v", func() int64 {
			if info != nil {
				return info.Size()
			}
			return -1
		}(), err)
	}
}

func TestResolveRejectsNestedSymlinkAndMountBoundary(t *testing.T) {
	base := t.TempDir()
	external := filepath.Join(base, "external")
	root := filepath.Join(external, "storage")
	r, err := LoadRestricted(filepath.Join(base, "storages.json"), filepath.Join(base, "d"), filepath.Join(base, "u"), []string{external})
	if err != nil {
		t.Fatal(err)
	}
	d, stores, rules := r.Snapshot()
	stores = append(storagesWithoutUsage(stores), Storage{ID: "mounted", Name: "Mounted", Path: root, Enabled: true})
	if err := r.Replace(d, stores, rules); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "nested"), 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "nested", "escape")); err != nil {
		t.Skip(err)
	}
	for _, name := range []string{"../outside", "nested/escape/file.bin"} {
		if _, err := r.Resolve("mounted", name, true); err == nil {
			t.Fatalf("unsafe path %q was accepted", name)
		}
	}
}

func storagesWithoutUsage(values []Storage) []Storage {
	for i := range values {
		values[i].UsedBytes = 0
	}
	return values
}
