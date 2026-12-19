package filestorage

import (
	"path/filepath"
	"strings"
	"testing"
)

func FuzzStorageResolve(f *testing.F) {
	base := f.TempDir()
	root := filepath.Join(base, "download")
	registry, err := Load(filepath.Join(base, "storages.json"), root, filepath.Join(base, "upload"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add("firmware/image.bin", false)
	f.Add("../secret", false)
	f.Add("..\\secret", true)
	f.Add("/absolute", true)
	f.Fuzz(func(t *testing.T, name string, write bool) {
		resolved, err := registry.Resolve("tftp-download", name, write)
		if err != nil {
			return
		}
		relative, err := filepath.Rel(root, resolved)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			t.Fatalf("storage path escaped root: name=%q resolved=%q", name, resolved)
		}
	})
}
