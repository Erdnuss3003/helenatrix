package tftp

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func FuzzParseRequest(f *testing.F) {
	f.Add([]byte{0, 1, 'f', '.', 'b', 'i', 'n', 0, 'o', 'c', 't', 'e', 't', 0})
	f.Add([]byte{0, 2, '.', '.', '/', 'x', 0, 'o', 'c', 't', 'e', 't', 0, 't', 's', 'i', 'z', 'e', 0, '4', '2', 0})
	f.Add([]byte{0, 1, 0})
	f.Fuzz(func(t *testing.T, packet []byte) {
		request, err := parseRequest(packet)
		if err != nil {
			return
		}
		if request.filename == "" || request.mode == "" {
			t.Fatal("accepted request without filename or mode")
		}
		for name, value := range request.options {
			if name == "" || value == "" || name != strings.ToLower(name) {
				t.Fatalf("non-canonical option accepted: %q=%q", name, value)
			}
		}
	})
}

func FuzzNegotiate(f *testing.F) {
	f.Add("1024", "5", "0")
	f.Add("8", "1", "0")
	f.Add("65536", "999", "-1")
	f.Fuzz(func(t *testing.T, blockSize, timeout, transferSize string) {
		options, err := negotiate(map[string]string{
			"blksize": blockSize,
			"timeout": timeout,
			"tsize":   transferSize,
		}, 1234, 3*time.Second)
		if err != nil {
			return
		}
		if options.blockSize < minBlockSize || options.blockSize > maxBlockSize {
			t.Fatalf("accepted block size outside bounds: %d", options.blockSize)
		}
		if options.timeout < time.Second || options.timeout > 255*time.Second {
			t.Fatalf("accepted timeout outside bounds: %s", options.timeout)
		}
		if options.options["tsize"] != "1234" {
			t.Fatalf("unexpected negotiated transfer size: %q", options.options["tsize"])
		}
	})
}

func FuzzSecurePath(f *testing.F) {
	root := f.TempDir()
	f.Add("firmware/image.bin")
	f.Add("../secret")
	f.Add("/etc/passwd")
	f.Add("..\\secret")
	f.Fuzz(func(t *testing.T, requested string) {
		resolved, err := securePath(root, requested)
		if err != nil {
			return
		}
		relative, err := filepath.Rel(root, resolved)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			t.Fatalf("path escaped root: request=%q resolved=%q", requested, resolved)
		}
	})
}
