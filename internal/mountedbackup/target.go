package mountedbackup

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Config struct{ Path, Subdirectory string }
type Status struct {
	Path      string `json:"path"`
	FreeBytes uint64 `json:"freeBytes"`
	Writable  bool   `json:"writable"`
}

func (config *Config) Normalize() error {
	config.Path = strings.TrimSpace(config.Path)
	config.Subdirectory = strings.TrimSpace(config.Subdirectory)
	if config.Path == "" || !filepath.IsAbs(config.Path) {
		return errors.New("mounted backup path must be absolute")
	}
	if strings.ContainsAny(config.Path, "\x00\r\n") {
		return errors.New("mounted backup path contains invalid characters")
	}
	if config.Subdirectory == "" {
		config.Subdirectory = "."
	}
	if strings.ContainsAny(config.Subdirectory, "\x00\r\n") {
		return errors.New("mounted backup subdirectory contains invalid characters")
	}
	clean := filepath.Clean(config.Subdirectory)
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return errors.New("mounted backup subdirectory must remain inside the target path")
	}
	config.Subdirectory = clean
	return nil
}

func (config Config) TargetPath() (string, error) {
	if err := config.Normalize(); err != nil {
		return "", err
	}
	return filepath.Join(config.Path, config.Subdirectory), nil
}

func Test(config Config) (Status, error) {
	target, err := config.TargetPath()
	if err != nil {
		return Status{}, err
	}
	if err := os.MkdirAll(target, 0o750); err != nil {
		return Status{}, fmt.Errorf("create mounted backup target: %w", err)
	}
	probe, err := os.CreateTemp(target, ".helenatrix-write-test-*")
	if err != nil {
		return Status{}, fmt.Errorf("write mounted backup target: %w", err)
	}
	name := probe.Name()
	if _, err = probe.WriteString("Helenatrix mounted backup test\n"); err == nil {
		err = probe.Sync()
	}
	if closeErr := probe.Close(); err == nil {
		err = closeErr
	}
	_ = os.Remove(name)
	if err != nil {
		return Status{}, fmt.Errorf("verify mounted backup target: %w", err)
	}
	free, err := freeBytes(target)
	if err != nil {
		return Status{}, fmt.Errorf("read mounted backup free space: %w", err)
	}
	return Status{Path: target, FreeBytes: free, Writable: true}, nil
}

func Upload(config Config, localPath string) error {
	target, err := config.TargetPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(target, 0o750); err != nil {
		return fmt.Errorf("create mounted backup target: %w", err)
	}
	source, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("open local backup: %w", err)
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	destination := filepath.Join(target, info.Name())
	if _, err := os.Stat(destination); err == nil {
		return errors.New("mounted backup already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	temporary := destination + ".partial"
	output, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("create mounted backup: %w", err)
	}
	_, copyErr := io.Copy(output, source)
	if copyErr == nil {
		copyErr = output.Sync()
	}
	closeErr := output.Close()
	if copyErr != nil {
		_ = os.Remove(temporary)
		return fmt.Errorf("copy mounted backup: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(temporary)
		return fmt.Errorf("close mounted backup: %w", closeErr)
	}
	if err := os.Rename(temporary, destination); err != nil {
		_ = os.Remove(temporary)
		return fmt.Errorf("publish mounted backup: %w", err)
	}
	remoteInfo, err := os.Stat(destination)
	if err != nil || remoteInfo.Size() != info.Size() {
		return errors.New("mounted backup size verification failed")
	}
	return nil
}
