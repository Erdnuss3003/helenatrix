package ftpserver

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestFTPSTLSVersionPolicy(t *testing.T) {
	_, _, _, config := startTestServer(t, TLSRequired)
	for _, tc := range []struct {
		name      string
		version   uint16
		wantError bool
	}{
		{name: "TLS 1.0 rejected", version: tls.VersionTLS10, wantError: true},
		{name: "TLS 1.1 rejected", version: tls.VersionTLS11, wantError: true},
		{name: "TLS 1.2 accepted", version: tls.VersionTLS12},
		{name: "TLS 1.3 accepted", version: tls.VersionTLS13},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := explicitTLSConnection(config.Address(), tc.version)
			if tc.wantError && err == nil {
				t.Fatalf("obsolete TLS version %x was accepted", tc.version)
			}
			if !tc.wantError && err != nil {
				t.Fatalf("supported TLS version %x failed: %v", tc.version, err)
			}
		})
	}
}

func TestFTPSCertificateRotationAffectsNewConnections(t *testing.T) {
	server, _, _, config := startTestServer(t, TLSRequired)
	first, err := explicitTLSConnection(config.Address(), tls.VersionTLS12)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	firstSerial := first.ConnectionState().PeerCertificates[0].SerialNumber.String()

	cert, key := writeCertificateWithValidity(t, t.TempDir(), 2002, time.Now().Add(-time.Hour), time.Now().Add(48*time.Hour))
	updated := server.Config()
	updated.CertificatePath = cert
	updated.PrivateKeyPath = key
	if err = server.ApplyConfig(updated); err != nil {
		t.Fatal(err)
	}
	second, err := explicitTLSConnection(config.Address(), tls.VersionTLS12)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	secondSerial := second.ConnectionState().PeerCertificates[0].SerialNumber.String()
	if firstSerial == secondSerial || secondSerial != "2002" {
		t.Fatalf("certificate rotation not visible to new clients: old=%s new=%s", firstSerial, secondSerial)
	}
	// Applying a new certificate intentionally restarts the listener and closes
	// existing sessions, preventing a mixed-certificate runtime.
	_ = first.SetDeadline(time.Now().Add(time.Second))
	_, _ = fmt.Fprint(first, "NOOP\r\n")
	if line, readErr := bufio.NewReader(first).ReadString('\n'); readErr == nil || line != "" {
		t.Fatalf("old TLS session remained active after rotation: %q %v", line, readErr)
	}
}

func TestFTPSRejectsExpiredCertificateInstall(t *testing.T) {
	dir := t.TempDir()
	cert, key := writeCertificateWithValidity(t, dir, 3003, time.Now().Add(-48*time.Hour), time.Now().Add(-24*time.Hour))
	certificatePEM, _ := os.ReadFile(cert)
	keyPEM, _ := os.ReadFile(key)
	if err := InstallCertificate(filepath.Join(dir, "installed.crt"), filepath.Join(dir, "installed.key"), certificatePEM, keyPEM); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expired certificate was not rejected: %v", err)
	}
}

func TestFTPSPassiveRangeAndNATAdvertisement(t *testing.T) {
	dir := t.TempDir()
	control := freePort(t)
	occupied, firstPassive, secondPassive := reserveFirstOfAdjacentPorts(t)
	defer occupied.Close()
	var err error
	config := DefaultConfig()
	config.Enabled = true
	config.ListenAddress = "127.0.0.1"
	config.PublicHost = "198.51.100.42"
	config.Port = control
	config.PassivePortStart = firstPassive
	config.PassivePortEnd = secondPassive
	config.TLSMode = TLSDisabled
	users, _ := LoadUserStore(filepath.Join(dir, "users.json"))
	if err = users.Upsert("tester", "a-strong-password", filepath.Join(dir, "home"), true, true, true); err != nil {
		t.Fatal(err)
	}
	server, err := New(config, users, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = server.Serve(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for !server.Status().Running && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	defer server.Stop()

	client := newFTPTestClient(t, config.Address())
	defer client.close()
	client.command(t, "USER tester", 331)
	client.command(t, "PASS a-strong-password", 230)
	pasv := client.command(t, "PASV", 227)
	if !strings.Contains(pasv, "198,51,100,42") {
		t.Fatalf("configured public NAT address missing from PASV response: %s", pasv)
	}
	port := parsePassivePort(t, pasv)
	if port == firstPassive || port < config.PassivePortStart || port > config.PassivePortEnd {
		t.Fatalf("passive port fallback failed: got %d range %d-%d", port, config.PassivePortStart, config.PassivePortEnd)
	}
}

func explicitTLSConnection(address string, version uint16) (*tls.Conn, error) {
	conn, err := net.DialTimeout("tcp", address, 2*time.Second)
	if err != nil {
		return nil, err
	}
	reader := bufio.NewReader(conn)
	if line, readErr := reader.ReadString('\n'); readErr != nil || !strings.HasPrefix(line, "220") {
		_ = conn.Close()
		return nil, fmt.Errorf("read greeting: %q %v", line, readErr)
	}
	if _, err = fmt.Fprint(conn, "AUTH TLS\r\n"); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if line, err := reader.ReadString('\n'); err != nil || !strings.HasPrefix(line, "234") {
		_ = conn.Close()
		return nil, fmt.Errorf("AUTH TLS rejected: %q %v", line, err)
	}
	tlsConn := tls.Client(conn, &tls.Config{InsecureSkipVerify: true, MinVersion: version, MaxVersion: version})
	if err = tlsConn.Handshake(); err != nil {
		_ = tlsConn.Close()
		return nil, err
	}
	return tlsConn, nil
}

func writeCertificateWithValidity(t *testing.T, dir string, serial int64, notBefore, notAfter time.Time) (string, string) {
	t.Helper()
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "localhost"}, NotBefore: notBefore, NotAfter: notAfter, KeyUsage: x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &privateKey.PublicKey, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, fmt.Sprintf("server-%d.crt", serial))
	keyPath := filepath.Join(dir, fmt.Sprintf("server-%d.key", serial))
	if err = os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(privateKey)}), 0600); err != nil {
		t.Fatal(err)
	}
	return certPath, keyPath
}

func parsePassivePort(t *testing.T, response string) int {
	t.Helper()
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(response[strings.Index(response, "("):], "("), ")"), ",")
	if len(parts) != 6 {
		t.Fatalf("invalid PASV response: %s", response)
	}
	high, _ := strconv.Atoi(parts[4])
	low, _ := strconv.Atoi(parts[5])
	return high*256 + low
}

func reserveFirstOfAdjacentPorts(t *testing.T) (net.Listener, int, int) {
	t.Helper()
	for port := 40000; port < 60000; port += 2 {
		first, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			continue
		}
		second, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port+1)))
		if err == nil {
			_ = second.Close()
			return first, port, port + 1
		}
		_ = first.Close()
	}
	t.Fatal("could not reserve adjacent passive ports")
	return nil, 0, 0
}
