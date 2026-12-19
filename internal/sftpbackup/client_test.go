package sftpbackup

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func TestSFTPConnectionAndUpload(t *testing.T) {
	serverSigner, _ := testSigner(t)
	clientSigner, clientKey := testSigner(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	serverConfig := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if string(key.Marshal()) != string(clientSigner.PublicKey().Marshal()) {
			return nil, errors.New("unexpected client key")
		}
		return nil, nil
	}}
	serverConfig.AddHostKey(serverSigner)
	go serveTestSFTP(listener, serverConfig)

	temp := t.TempDir()
	keyPath := filepath.Join(temp, "id_ed25519")
	if err := os.WriteFile(keyPath, clientKey, 0o600); err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(temp, "sftp-integration-backup.bin")
	want := []byte("Helenatrix SFTP integration test")
	if err := os.WriteFile(local, want, 0o600); err != nil {
		t.Fatal(err)
	}
	working, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	remote := filepath.Join(working, filepath.Base(local))
	t.Cleanup(func() { _ = os.Remove(remote); _ = os.Remove(remote + ".partial") })
	address := listener.Addr().(*net.TCPAddr)
	discovered, algorithm, err := DiscoverHostKey("127.0.0.1", address.Port, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if discovered != ssh.FingerprintSHA256(serverSigner.PublicKey()) || algorithm != serverSigner.PublicKey().Type() {
		t.Fatalf("unexpected discovered host key: %q %q", algorithm, discovered)
	}
	config := Config{Host: "127.0.0.1", Port: address.Port, Username: "backup", RemotePath: ".", HostKeySHA256: ssh.FingerprintSHA256(serverSigner.PublicKey()), PrivateKeyPath: keyPath, Timeout: 5 * time.Second}
	if err := Test(config); err != nil {
		t.Fatal(err)
	}
	if err := Upload(config, local); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(remote)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("uploaded data=%q", got)
	}
	if err := Upload(config, local); err == nil {
		t.Fatal("expected existing remote backup to be rejected")
	}
	config.HostKeySHA256 = "SHA256:invalid"
	if err := Test(config); err == nil {
		t.Fatal("expected mismatched host key to be rejected")
	}
}

func testSigner(t *testing.T) (ssh.Signer, []byte) {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	data := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded})
	signer, err := ssh.ParsePrivateKey(data)
	if err != nil {
		t.Fatal(err)
	}
	return signer, data
}

func serveTestSFTP(listener net.Listener, configuration *ssh.ServerConfig) {
	for {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		go serveTestSFTPConnection(connection, configuration)
	}
}

func serveTestSFTPConnection(connection net.Conn, configuration *ssh.ServerConfig) {
	_, channels, requests, err := ssh.NewServerConn(connection, configuration)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(requests)
	for incoming := range channels {
		if incoming.ChannelType() != "session" {
			_ = incoming.Reject(ssh.UnknownChannelType, "session required")
			continue
		}
		channel, channelRequests, err := incoming.Accept()
		if err != nil {
			return
		}
		go func() {
			for request := range channelRequests {
				accepted := request.Type == "subsystem" && len(request.Payload) >= 4 && string(request.Payload[4:]) == "sftp"
				_ = request.Reply(accepted, nil)
				if accepted {
					server, err := sftp.NewServer(channel)
					if err == nil {
						_ = server.Serve()
						_ = server.Close()
					}
					return
				}
			}
		}()
	}
}
