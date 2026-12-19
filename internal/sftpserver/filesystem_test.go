package sftpserver

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkg/sftp"
)

func TestFilesystemCreatesAndPublishesNewFile(t *testing.T) {
	root := t.TempDir()
	fs := &filesystem{root: root, read: true, write: true, storage: "data"}
	writer, err := fs.Filewrite(&sftp.Request{Filepath: "/new.bin", Flags: 0x00000002 | 0x00000008 | 0x00000010})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = writer.WriteAt([]byte("new"), 0); err != nil {
		t.Fatal(err)
	}
	closer, ok := writer.(io.Closer)
	if !ok {
		t.Fatal("writer does not implement io.Closer")
	}
	if err = closer.Close(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(root, "new.bin"))
	if err != nil || string(content) != "new" {
		t.Fatalf("published content=%q err=%v", content, err)
	}
}

func TestFilesystemSupportsFilenameAndSizeBoundaries(t *testing.T) {
	root := t.TempDir()
	fs := &filesystem{root: root, read: true, write: true, storage: "data"}
	cases := []struct {
		name string
		size int64
	}{
		{name: "Überblick Größe 2026.txt", size: 0},
		{name: "release (final) + build_01 @ lab.bin", size: 4},
		{name: strings.Repeat("s", 220) + ".bin", size: 8},
		{name: "gross-256MiB.bin", size: 256 << 20},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			writer, err := fs.Filewrite(&sftp.Request{Filepath: "/" + tc.name, Flags: 0x00000002 | 0x00000008 | 0x00000010})
			if err != nil {
				t.Fatal(err)
			}
			if tc.size > 0 {
				if file, ok := writer.(*policyWriter); ok {
					if err := file.Truncate(tc.size); err != nil {
						t.Fatal(err)
					}
				} else if _, err := writer.WriteAt([]byte{1}, tc.size-1); err != nil {
					t.Fatal(err)
				}
			}
			closer, ok := writer.(io.Closer)
			if !ok {
				t.Fatal("writer does not implement io.Closer")
			}
			if err := closer.Close(); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(filepath.Join(root, tc.name))
			if err != nil || info.Size() != tc.size {
				t.Fatalf("stored size=%v want=%d err=%v", func() int64 {
					if info != nil {
						return info.Size()
					}
					return -1
				}(), tc.size, err)
			}
		})
	}
}

func TestFilesystemRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Skip(err)
	}
	fs := &filesystem{root: root, read: true, write: true}
	if _, err := fs.resolve("/escape/file", true); err == nil {
		t.Fatal("symlink escape was accepted")
	}
}

func TestFilesystemAccessEvaluatorBlocksRead(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "blocked"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	fs := &filesystem{root: root, read: true, storage: "data", remote: "192.0.2.1:22", access: func(client, storage, protocol, operation string) bool { return false }}
	if _, err := fs.Fileread(&sftp.Request{Filepath: "/blocked"}); !os.IsPermission(err) {
		t.Fatalf("expected permission error, got %v", err)
	}
}

func TestPolicyWriterPublishesAtomicallyAndPreservesTargetOnDenial(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "firmware.bin")
	if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	deniedTemp, err := os.CreateTemp(root, ".sftp-upload-*")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deniedTemp.Write([]byte("denied")); err != nil {
		t.Fatal(err)
	}
	denied := &policyWriter{File: deniedTemp, storage: "data", path: target, temporary: deniedTemp.Name(), commit: func(string, string, int64, func() error) error { return os.ErrPermission }}
	if err := denied.Close(); !os.IsPermission(err) {
		t.Fatalf("expected policy denial, got %v", err)
	}
	content, _ := os.ReadFile(target)
	if string(content) != "original" {
		t.Fatalf("denied upload replaced target: %q", content)
	}

	acceptedTemp, err := os.CreateTemp(root, ".sftp-upload-*")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acceptedTemp.Write([]byte("replacement")); err != nil {
		t.Fatal(err)
	}
	accepted := &policyWriter{File: acceptedTemp, storage: "data", path: target, temporary: acceptedTemp.Name(), commit: func(_ string, _ string, _ int64, publish func() error) error { return publish() }}
	if err := accepted.Close(); err != nil {
		t.Fatal(err)
	}
	content, _ = os.ReadFile(target)
	if string(content) != "replacement" {
		t.Fatalf("accepted upload was not published: %q", content)
	}
}
