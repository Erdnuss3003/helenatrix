package sftpserver

import (
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"helenatrix/internal/ftpserver"
)

func TestPasswordLoginUploadAndDownload(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()
	directory := t.TempDir()
	users, err := ftpserver.LoadUserStore(filepath.Join(directory, "users.json"))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(directory, "root")
	if err := users.Upsert("tester", "a-secure-test-password", root, true, true, true); err != nil {
		t.Fatal(err)
	}
	server, err := New(Config{Enabled: true, ListenAddress: "127.0.0.1", Port: port, HostKeyPath: filepath.Join(directory, "host-key"), MaxConnections: 5, IdleSeconds: 30}, users, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer server.Stop()
	sshClient, err := ssh.Dial("tcp", server.Status().Address, &ssh.ClientConfig{User: "tester", Auth: []ssh.AuthMethod{ssh.Password("a-secure-test-password")}, HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer sshClient.Close()
	client, err := sftp.NewClient(sshClient)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	file, err := client.Create("hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.Write([]byte("Helenatrix SFTP")); err != nil {
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "hello.txt"))
	if err != nil || string(data) != "Helenatrix SFTP" {
		t.Fatalf("uploaded data=%q err=%v", data, err)
	}
	download, err := client.Open("hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	data, err = io.ReadAll(download)
	if err != nil || string(data) != "Helenatrix SFTP" {
		t.Fatalf("downloaded data=%q err=%v", data, err)
	}
}
