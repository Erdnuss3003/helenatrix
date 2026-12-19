package ftpserver

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestJailClampsTraversalToRoot(t *testing.T) {
	root := t.TempDir()
	j, err := newJail(root)
	if err != nil {
		t.Fatal(err)
	}
	virtual, real, err := j.existing("/", "../../")
	if err != nil {
		t.Fatal(err)
	}
	if virtual != "/" || real != root {
		t.Fatalf("unexpected resolution %q %q", virtual, real)
	}
}
func TestJailRejectsSymlinkComponents(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation normally requires additional privilege")
	}
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	_ = os.Mkdir(root, 0700)
	_ = os.Mkdir(outside, 0700)
	_ = os.WriteFile(filepath.Join(outside, "secret"), []byte("secret"), 0600)
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	j, _ := newJail(root)
	if _, _, err := j.existing("/", "escape/secret"); err == nil {
		t.Fatal("symlink escape was accepted")
	}
}
