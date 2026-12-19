package ftpserver

import (
	"bufio"
	"bytes"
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
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

type ftpTestClient struct {
	conn   net.Conn
	reader *bufio.Reader
	writer *bufio.Writer
}

func newFTPTestClient(t *testing.T, address string) *ftpTestClient {
	t.Helper()
	conn, err := net.DialTimeout("tcp", address, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c := &ftpTestClient{conn: conn, reader: bufio.NewReader(conn), writer: bufio.NewWriter(conn)}
	c.expect(t, 220)
	return c
}
func (c *ftpTestClient) command(t *testing.T, command string, code int) string {
	t.Helper()
	if _, err := fmt.Fprintf(c.writer, "%s\r\n", command); err != nil {
		t.Fatal(err)
	}
	if err := c.writer.Flush(); err != nil {
		t.Fatal(err)
	}
	return c.expect(t, code)
}
func (c *ftpTestClient) commandMulti(t *testing.T, command string, code int) []string {
	t.Helper()
	if _, err := fmt.Fprintf(c.writer, "%s\r\n", command); err != nil {
		t.Fatal(err)
	}
	if err := c.writer.Flush(); err != nil {
		t.Fatal(err)
	}
	prefix := strconv.Itoa(code)
	var lines []string
	for {
		line, err := c.reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		line = strings.TrimSpace(line)
		lines = append(lines, line)
		if strings.HasPrefix(line, prefix+" ") {
			return lines
		}
		if !strings.HasPrefix(line, prefix+"-") && len(lines) == 1 {
			t.Fatalf("expected FTP %d, got %q", code, line)
		}
	}
}
func (c *ftpTestClient) expect(t *testing.T, code int) string {
	t.Helper()
	line, err := c.reader.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(line, strconv.Itoa(code)) {
		t.Fatalf("expected FTP %d, got %q", code, line)
	}
	return strings.TrimSpace(line)
}
func (c *ftpTestClient) expectOneOf(t *testing.T, codes ...int) string {
	t.Helper()
	line, err := c.reader.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range codes {
		if strings.HasPrefix(line, strconv.Itoa(code)) {
			return strings.TrimSpace(line)
		}
	}
	t.Fatalf("expected one of FTP %v, got %q", codes, line)
	return ""
}
func (c *ftpTestClient) close() { _ = c.conn.Close() }

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}
func startTestServer(t *testing.T, tlsMode string) (*Server, *UserStore, context.CancelFunc, Config) {
	t.Helper()
	dir := t.TempDir()
	control := freePort(t)
	passive := freePort(t)
	config := DefaultConfig()
	config.Enabled = true
	config.ListenAddress = "127.0.0.1"
	config.Port = control
	config.PassivePortStart = passive
	config.PassivePortEnd = passive
	config.TLSMode = tlsMode
	if tlsMode != TLSDisabled {
		config.CertificatePath, config.PrivateKeyPath = writeTestCertificate(t, dir)
	}
	store, err := LoadUserStore(filepath.Join(dir, "users.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Upsert("tester", "a-strong-password", filepath.Join(dir, "home"), true, true, true); err != nil {
		t.Fatal(err)
	}
	server, err := New(config, store, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = server.Serve(ctx) }()
	deadline := time.Now().Add(2 * time.Second)
	for !server.Status().Running && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !server.Status().Running {
		t.Fatal("FTP server did not start")
	}
	t.Cleanup(func() { cancel(); _ = server.Stop() })
	return server, store, cancel, config
}

func TestPlainFTPLoginUploadAndDownload(t *testing.T) {
	server, store, _, config := startTestServer(t, TLSDisabled)
	events := make(chan TransferEvent, 4)
	server.SetTransferHandler(func(event TransferEvent) { events <- event })
	client := newFTPTestClient(t, config.Address())
	defer client.close()
	client.command(t, "USER tester", 331)
	client.command(t, "PASS a-strong-password", 230)
	pasv := client.command(t, "PASV", 227)
	address := parsePASV(t, pasv)
	data, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	client.command(t, "STOR hello.txt", 150)
	_, _ = io.WriteString(data, "hello from FTP")
	_ = data.Close()
	client.expect(t, 226)
	root := store.List()[0].Root
	content, err := os.ReadFile(filepath.Join(root, "hello.txt"))
	if err != nil || string(content) != "hello from FTP" {
		t.Fatalf("unexpected upload: %q %v", content, err)
	}
	pasv = client.command(t, "PASV", 227)
	address = parsePASV(t, pasv)
	data, err = net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	client.command(t, "RETR hello.txt", 150)
	downloaded, err := io.ReadAll(data)
	if err != nil {
		t.Fatal(err)
	}
	_ = data.Close()
	client.expect(t, 226)
	if string(downloaded) != "hello from FTP" {
		t.Fatalf("unexpected download %q", downloaded)
	}
	status := server.Status()
	if status.BytesSent == 0 || status.BytesReceived == 0 {
		t.Fatalf("transfer counters missing: %+v", status)
	}
	var observed []TransferEvent
	for len(observed) < 4 {
		select {
		case event := <-events:
			observed = append(observed, event)
		case <-time.After(time.Second):
			t.Fatalf("missing transfer events: %+v", observed)
		}
	}
	if observed[0].Type != "started" || observed[1].Type != "completed" || observed[0].ID == "" || observed[0].ID != observed[1].ID {
		t.Fatalf("invalid upload event lifecycle: %+v", observed[:2])
	}
	if observed[2].Type != "started" || observed[3].Type != "completed" || observed[2].ID == "" || observed[2].ID != observed[3].ID {
		t.Fatalf("invalid download event lifecycle: %+v", observed[2:])
	}
}

func TestFTPFilenameAndContentBoundaries(t *testing.T) {
	_, store, _, config := startTestServer(t, TLSDisabled)
	client := newFTPTestClient(t, config.Address())
	defer client.close()
	client.command(t, "USER tester", 331)
	client.command(t, "PASS a-strong-password", 230)

	cases := []struct {
		name    string
		payload []byte
	}{
		{name: "Überblick Größe 2026.txt", payload: []byte("utf-8")},
		{name: "release (final) + build_01 @ lab.bin", payload: []byte("special")},
		{name: strings.Repeat("f", 220) + ".bin", payload: []byte("long")},
		{name: "leer.bin", payload: nil},
		{name: "gross-16MiB.bin", payload: bytes.Repeat([]byte{0x5a}, 16<<20)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			address := parsePASV(t, client.command(t, "PASV", 227))
			data, err := net.Dial("tcp", address)
			if err != nil {
				t.Fatal(err)
			}
			client.command(t, "STOR "+tc.name, 150)
			if _, err := data.Write(tc.payload); err != nil {
				t.Fatal(err)
			}
			_ = data.Close()
			client.expect(t, 226)

			address = parsePASV(t, client.command(t, "PASV", 227))
			data, err = net.Dial("tcp", address)
			if err != nil {
				t.Fatal(err)
			}
			client.command(t, "RETR "+tc.name, 150)
			downloaded, err := io.ReadAll(data)
			if err != nil {
				t.Fatal(err)
			}
			_ = data.Close()
			client.expect(t, 226)
			if !bytes.Equal(downloaded, tc.payload) {
				t.Fatalf("download mismatch: got %d bytes want %d", len(downloaded), len(tc.payload))
			}
			if info, err := os.Stat(filepath.Join(store.List()[0].Root, tc.name)); err != nil || info.Size() != int64(len(tc.payload)) {
				t.Fatalf("stored file mismatch: size=%v err=%v", func() int64 {
					if info != nil {
						return info.Size()
					}
					return -1
				}(), err)
			}
		})
	}
}

func TestFTPRejectsTraversalAndBadPassword(t *testing.T) {
	_, _, _, config := startTestServer(t, TLSDisabled)
	client := newFTPTestClient(t, config.Address())
	defer client.close()
	client.command(t, "USER tester", 331)
	client.command(t, "PASS wrong-password", 530)
	client.command(t, "USER tester", 331)
	client.command(t, "PASS a-strong-password", 230)
	client.command(t, "CWD ../../", 250)
	line := client.command(t, "PWD", 257)
	if !strings.Contains(line, `"/"`) {
		t.Fatalf("root escape detected: %q", line)
	}
}

func TestFTPBlocksRepeatedAuthenticationFailuresByIP(t *testing.T) {
	server, _, _, config := startTestServer(t, TLSDisabled)
	updated := server.Config()
	updated.LoginMaxAttempts = 2
	updated.LoginWindowSeconds = 60
	updated.LoginBlockSeconds = 60
	if err := server.ApplyConfig(updated); err != nil {
		t.Fatal(err)
	}
	client := newFTPTestClient(t, config.Address())
	defer client.close()
	for range 2 {
		client.command(t, "USER tester", 331)
		client.command(t, "PASS wrong-password", 530)
	}
	client.command(t, "USER tester", 331)
	client.command(t, "PASS a-strong-password", 421)
}

func TestFTPUploadLimitLeavesNoPartialDestination(t *testing.T) {
	server, store, _, config := startTestServer(t, TLSDisabled)
	updated := server.Config()
	updated.MaxFileSizeMib = 1
	if err := server.ApplyConfig(updated); err != nil {
		t.Fatal(err)
	}
	client := newFTPTestClient(t, config.Address())
	defer client.close()
	client.command(t, "USER tester", 331)
	client.command(t, "PASS a-strong-password", 230)
	address := parsePASV(t, client.command(t, "PASV", 227))
	data, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	client.command(t, "STOR too-large.bin", 150)
	_, _ = io.Copy(data, bytes.NewReader(make([]byte, (1<<20)+1)))
	_ = data.Close()
	client.expect(t, 426)
	if _, err = os.Stat(filepath.Join(store.List()[0].Root, "too-large.bin")); !os.IsNotExist(err) {
		t.Fatalf("oversized upload left a destination file: %v", err)
	}
}

func TestExplicitFTPSRequiresTLSAndPrivateData(t *testing.T) {
	_, _, _, config := startTestServer(t, TLSRequired)
	client := newFTPTestClient(t, config.Address())
	defer client.close()
	client.command(t, "USER tester", 534)
	client.command(t, "AUTH TLS", 234)
	tlsConn := tls.Client(client.conn, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12})
	if err := tlsConn.Handshake(); err != nil {
		t.Fatal(err)
	}
	client.conn = tlsConn
	client.reader = bufio.NewReader(tlsConn)
	client.writer = bufio.NewWriter(tlsConn)
	client.command(t, "PBSZ 0", 200)
	client.command(t, "PROT P", 200)
	client.command(t, "USER tester", 331)
	client.command(t, "PASS a-strong-password", 230)
}

func parsePASV(t *testing.T, line string) string {
	t.Helper()
	match := regexp.MustCompile(`\((\d+),(\d+),(\d+),(\d+),(\d+),(\d+)\)`).FindStringSubmatch(line)
	if len(match) != 7 {
		t.Fatalf("invalid PASV response %q", line)
	}
	values := make([]int, 6)
	for i := range values {
		values[i], _ = strconv.Atoi(match[i+1])
	}
	return fmt.Sprintf("%d.%d.%d.%d:%d", values[0], values[1], values[2], values[3], values[4]*256+values[5])
}

func writeTestCertificate(t *testing.T, dir string) (string, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, "server.crt")
	keyPath := filepath.Join(dir, "server.key")
	if err = os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0600); err != nil {
		t.Fatal(err)
	}
	return certPath, keyPath
}

func TestFTPAccessEvaluatorBlocksOperation(t *testing.T) {
	server, store, _, config := startTestServer(t, TLSDisabled)
	root := store.List()[0].Root
	if err := os.WriteFile(filepath.Join(root, "blocked.bin"), []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	called := false
	server.SetAccessEvaluator(func(client, storage, protocol, operation string) bool {
		called = true
		if protocol != "ftp" || operation != "download" {
			t.Fatalf("unexpected policy input %s %s", protocol, operation)
		}
		return false
	})
	client := newFTPTestClient(t, config.Address())
	defer client.close()
	client.command(t, "USER tester", 331)
	client.command(t, "PASS a-strong-password", 230)
	client.command(t, "RETR blocked.bin", 550)
	if !called {
		t.Fatal("access evaluator was not called")
	}
}

// TestFTPClientCompatibilityMatrix executes the command sequences and data
// channel variants used by the clients named in the supported-client matrix.
// It deliberately uses no client SDK, so protocol compatibility remains
// independently testable without shipping third-party client code.
func TestFTPClientCompatibilityMatrix(t *testing.T) {
	profiles := []struct {
		name         string
		extendedPASV bool
		listCommand  string
	}{
		{name: "FileZilla", listCommand: "LIST -a"},
		{name: "WinSCP", listCommand: "LIST -a"},
		{name: "curl", extendedPASV: true, listCommand: "LIST"},
		{name: "Linux ftp", listCommand: "NLST"},
	}
	for _, profile := range profiles {
		t.Run(profile.name, func(t *testing.T) {
			_, store, _, config := startTestServer(t, TLSDisabled)
			client := newFTPTestClient(t, config.Address())
			defer client.close()
			features := strings.Join(client.commandMulti(t, "FEAT", 211), "\n")
			for _, feature := range []string{"UTF8", "EPSV", "PASV", "REST STREAM"} {
				if !strings.Contains(features, feature) {
					t.Fatalf("%s profile requires feature %s", profile.name, feature)
				}
			}
			client.command(t, "SYST", 215)
			client.command(t, "OPTS UTF8 ON", 200)
			client.command(t, "USER tester", 331)
			client.command(t, "PASS a-strong-password", 230)
			client.command(t, "TYPE I", 200)

			payload := bytes.Repeat([]byte(profile.name+"\n"), 1<<17)
			filename := strings.ToLower(strings.ReplaceAll(profile.name, " ", "-")) + "-large.bin"
			data := openProfileDataConnection(t, client, profile.extendedPASV)
			client.command(t, "STOR "+filename, 150)
			if _, err := data.Write(payload); err != nil {
				t.Fatal(err)
			}
			_ = data.Close()
			client.expect(t, 226)

			data = openProfileDataConnection(t, client, profile.extendedPASV)
			client.command(t, profile.listCommand, 150)
			listing, err := io.ReadAll(data)
			if err != nil {
				t.Fatal(err)
			}
			_ = data.Close()
			client.expect(t, 226)
			if !bytes.Contains(listing, []byte(filename)) {
				t.Fatalf("%s listing did not contain %s", profile.name, filename)
			}

			data = openProfileDataConnection(t, client, profile.extendedPASV)
			client.command(t, "RETR "+filename, 150)
			downloaded, err := io.ReadAll(data)
			if err != nil {
				t.Fatal(err)
			}
			_ = data.Close()
			client.expect(t, 226)
			if !bytes.Equal(downloaded, payload) {
				t.Fatalf("%s roundtrip mismatch", profile.name)
			}

			// A client-side download abort must not modify or remove the source.
			data = openProfileDataConnection(t, client, profile.extendedPASV)
			client.command(t, "RETR "+filename, 150)
			buffer := make([]byte, 4096)
			_, _ = data.Read(buffer)
			_ = data.Close()
			_ = client.expectOneOf(t, 226, 426)
			stored, err := os.ReadFile(filepath.Join(store.List()[0].Root, filename))
			if err != nil || !bytes.Equal(stored, payload) {
				t.Fatalf("%s abort changed source file", profile.name)
			}
			client.command(t, "QUIT", 221)
		})
	}
}

func openProfileDataConnection(t *testing.T, client *ftpTestClient, extended bool) net.Conn {
	t.Helper()
	address := ""
	if extended {
		line := client.command(t, "EPSV", 229)
		match := regexp.MustCompile(`\(\|\|\|(\d+)\|\)`).FindStringSubmatch(line)
		if len(match) != 2 {
			t.Fatalf("invalid EPSV response %q", line)
		}
		host, _, _ := net.SplitHostPort(client.conn.RemoteAddr().String())
		address = net.JoinHostPort(host, match[1])
	} else {
		address = parsePASV(t, client.command(t, "PASV", 227))
	}
	data, err := net.DialTimeout("tcp", address, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
