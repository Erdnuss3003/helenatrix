package ftpserver

import (
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"
)

func TestInitialTLS(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ftp.json")
	c := DefaultConfig()
	if err := EnsureInitialTLS(path, &c, "192.0.2.10"); err != nil {
		t.Fatal(err)
	}
	pair, err := tls.LoadX509KeyPair(c.CertificatePath, c.PrivateKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || leaf.VerifyHostname("192.0.2.10") != nil {
		t.Fatal("configured IP missing from certificate")
	}
	saved, err := LoadConfig(path)
	if err != nil || saved.Enabled || saved.TLSMode != TLSRequired || saved.CertificatePath != c.CertificatePath || saved.PrivateKeyPath != c.PrivateKeyPath {
		t.Fatal("unexpected persistent defaults", err)
	}
	original, err := os.ReadFile(c.PrivateKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureInitialTLS(path, &saved, ""); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(c.CertificatePath); err != nil {
		t.Fatal(err)
	}
	blank := DefaultConfig()
	if EnsureInitialTLS(path, &blank, "") == nil {
		t.Fatal("partial key pair accepted")
	}
	if key, err := os.ReadFile(c.PrivateKeyPath); err != nil || string(key) != string(original) {
		t.Fatal("private key replaced")
	}
}
