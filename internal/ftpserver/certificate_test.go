package ftpserver

import (
	"path/filepath"
	"testing"
	"time"
)

func TestGenerateSelfSignedCertificate(t *testing.T) {
	directory := t.TempDir()
	certificate := filepath.Join(directory, "ftp.crt")
	key := filepath.Join(directory, "ftp.key")
	info, err := GenerateSelfSignedCertificate(certificate, key, []string{"localhost", "127.0.0.1", "ftp.example.test"}, 30)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Configured || !info.SelfSigned || time.Until(info.NotAfter) < 29*24*time.Hour {
		t.Fatalf("unexpected certificate info: %+v", info)
	}
	config := DefaultConfig()
	config.Enabled = true
	config.ListenAddress = "127.0.0.1"
	config.Port = freePort(t)
	config.PassivePortStart = freePort(t)
	config.PassivePortEnd = config.PassivePortStart
	config.CertificatePath = certificate
	config.PrivateKeyPath = key
	users, _ := LoadUserStore(filepath.Join(directory, "users.json"))
	if _, err = New(config, users, nil); err != nil {
		t.Fatal(err)
	}
}
