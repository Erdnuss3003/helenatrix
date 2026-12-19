package operations

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEvaluateReportsServiceAndCertificateProblems(t *testing.T) {
	certificate := writeCertificate(t, time.Now().Add(12*time.Hour))
	status := Evaluate(context.Background(), Input{
		Config: Config{DiskWarningPercent: 0, CertificateWarningAge: 24 * time.Hour},
		Paths:  []string{t.TempDir()}, CertificatePath: certificate,
		Services: []Service{{Name: "tftp", Enabled: true, Running: false}},
	})
	if status.Healthy || !contains(status.Issues, "service.tftp.down") || !contains(status.Issues, "certificate.expiring") {
		t.Fatalf("unexpected operational status: %+v", status)
	}
}

func TestSNTPDriftIsDetected(t *testing.T) {
	address := startSNTPServer(t, time.Now().Add(5*time.Minute))
	host, portText, _ := net.SplitHostPort(address)
	port, _ := net.LookupPort("udp", portText)
	status := Evaluate(context.Background(), Input{Config: Config{
		TimeCheckEnabled: true, TimeServer: host, TimePort: port, MaxClockDrift: 30 * time.Second,
		DiskWarningPercent: 0,
	}})
	if status.Time.Healthy || !contains(status.Issues, "time.drift") || status.Time.OffsetMillis < 240000 {
		t.Fatalf("clock drift was not detected: %+v", status.Time)
	}
}

func startSNTPServer(t *testing.T, reference time.Time) string {
	t.Helper()
	listener, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		buffer := make([]byte, 48)
		_, remote, err := listener.ReadFrom(buffer)
		if err != nil {
			return
		}
		response := make([]byte, 48)
		response[0] = 0x24
		seconds := uint64(reference.Unix()) + 2208988800
		binary.BigEndian.PutUint32(response[40:44], uint32(seconds))
		fraction := (uint64(reference.Nanosecond()) << 32) / 1_000_000_000
		binary.BigEndian.PutUint32(response[44:48], uint32(fraction))
		_, _ = listener.WriteTo(response, remote)
	}()
	return listener.LocalAddr().String()
}

func writeCertificate(t *testing.T, notAfter time.Time) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: notAfter}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "server.crt")
	if err = os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
