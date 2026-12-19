package installation

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Manager struct {
	mu                                 sync.RWMutex
	installationID, installationIDPath string
}

func NewManager(path string) (*Manager, error) {
	id, err := loadOrCreateInstallationID(path)
	if err != nil {
		return nil, err
	}
	return &Manager{installationID: id, installationIDPath: path}, nil
}
func (m *Manager) ID() string { m.mu.RLock(); defer m.mu.RUnlock(); return m.installationID }

type IdentityBackup struct {
	InstallationID string `json:"installationId" yaml:"installationId"`
	Legacy         string `json:"-" yaml:"licenseYAML,omitempty"`
}

func (m *Manager) BackupIdentity() (IdentityBackup, error) {
	return IdentityBackup{InstallationID: m.ID()}, nil
}
func (m *Manager) RestoreIdentity(b IdentityBackup) error {
	id := strings.TrimSpace(b.InstallationID)
	if !validInstallationID(id) {
		return errors.New("invalid installation ID")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := writeSecureFile(m.installationIDPath, []byte(id+"\n")); err != nil {
		return err
	}
	m.installationID = id
	return nil
}
func validInstallationID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for index, character := range value {
		if index == 8 || index == 13 || index == 18 || index == 23 {
			if character != '-' {
				return false
			}
			continue
		}
		if !((character >= '0' && character <= '9') || (character >= 'a' && character <= 'f') || (character >= 'A' && character <= 'F')) {
			return false
		}
	}
	return true
}

func loadOrCreateInstallationID(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		value := strings.TrimSpace(string(data))
		if value == "" {
			return "", errors.New("installation ID file is empty")
		}
		return value, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("read installation ID: %w", err)
	}
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(value)
	id := fmt.Sprintf("%s-%s-%s-%s-%s", encoded[0:8], encoded[8:12], encoded[12:16], encoded[16:20], encoded[20:32])
	if err := writeSecureFile(path, []byte(id+"\n")); err != nil {
		return "", fmt.Errorf("persist installation ID: %w", err)
	}
	return id, nil
}

func writeSecureFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".identity-*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
