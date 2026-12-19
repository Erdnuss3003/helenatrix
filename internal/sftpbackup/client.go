package sftpbackup

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

var errHostKeyObserved = errors.New("SFTP host key observed")

type Config struct {
	Host           string
	Port           int
	Username       string
	RemotePath     string
	HostKeySHA256  string
	PrivateKeyPath string
	Timeout        time.Duration
}

func ValidatePrivateKey(filename string) error {
	data, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("read SFTP private key: %w", err)
	}
	if _, err := ssh.ParsePrivateKey(data); err != nil {
		return fmt.Errorf("parse SFTP private key: %w", err)
	}
	return nil
}

// DiscoverHostKey performs only the SSH transport handshake. The returned key
// is intentionally not trusted or persisted; an administrator must compare
// and explicitly confirm its fingerprint before it can become the pinned key.
func DiscoverHostKey(host string, port int, timeout time.Duration) (string, string, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return "", "", errors.New("SFTP host is required")
	}
	if port == 0 {
		port = 22
	}
	if port < 1 || port > 65535 {
		return "", "", errors.New("SFTP port must be between 1 and 65535")
	}
	if timeout == 0 {
		timeout = 10 * time.Second
	}
	if timeout < time.Second || timeout > 5*time.Minute {
		return "", "", errors.New("SFTP timeout must be between 1 and 300 seconds")
	}
	connection, err := net.DialTimeout("tcp", net.JoinHostPort(host, fmt.Sprint(port)), timeout)
	if err != nil {
		return "", "", fmt.Errorf("connect SFTP host key discovery: %w", err)
	}
	defer connection.Close()
	_ = connection.SetDeadline(time.Now().Add(timeout))
	var fingerprint, algorithm string
	configuration := &ssh.ClientConfig{
		User: "helenatrix-host-key-discovery",
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			fingerprint, algorithm = ssh.FingerprintSHA256(key), key.Type()
			return errHostKeyObserved
		},
		Timeout: timeout,
	}
	_, _, _, err = ssh.NewClientConn(connection, net.JoinHostPort(host, fmt.Sprint(port)), configuration)
	if !errors.Is(err, errHostKeyObserved) || fingerprint == "" {
		return "", "", fmt.Errorf("read SFTP host key: %w", err)
	}
	return fingerprint, algorithm, nil
}

func (config *Config) Normalize() error {
	config.Host = strings.TrimSpace(config.Host)
	config.Username = strings.TrimSpace(config.Username)
	config.RemotePath = strings.TrimSpace(config.RemotePath)
	config.HostKeySHA256 = strings.TrimSpace(config.HostKeySHA256)
	if config.Port == 0 {
		config.Port = 22
	}
	if config.Timeout == 0 {
		config.Timeout = 10 * time.Second
	}
	if config.RemotePath == "" {
		config.RemotePath = "."
	}
	if config.Host == "" || config.Username == "" || config.HostKeySHA256 == "" || config.PrivateKeyPath == "" {
		return errors.New("SFTP host, username, host key fingerprint, and private key are required")
	}
	if config.Port < 1 || config.Port > 65535 {
		return errors.New("SFTP port must be between 1 and 65535")
	}
	if config.Timeout < time.Second || config.Timeout > 5*time.Minute {
		return errors.New("SFTP timeout must be between 1 and 300 seconds")
	}
	if !strings.HasPrefix(config.HostKeySHA256, "SHA256:") {
		return errors.New("SFTP host key fingerprint must use SHA256 format")
	}
	return nil
}

func connect(input Config) (*ssh.Client, *sftp.Client, error) {
	config := input
	if err := config.Normalize(); err != nil {
		return nil, nil, err
	}
	key, err := os.ReadFile(config.PrivateKeyPath)
	if err != nil {
		return nil, nil, fmt.Errorf("read SFTP private key: %w", err)
	}
	signer, err := ssh.ParsePrivateKey(key)
	if err != nil {
		return nil, nil, fmt.Errorf("parse SFTP private key: %w", err)
	}
	wanted := []byte(config.HostKeySHA256)
	sshConfig := &ssh.ClientConfig{
		User: config.Username,
		Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			actual := []byte(ssh.FingerprintSHA256(key))
			if len(actual) != len(wanted) || subtle.ConstantTimeCompare(actual, wanted) != 1 {
				return errors.New("SFTP host key fingerprint does not match")
			}
			return nil
		},
		Timeout: config.Timeout,
	}
	sshClient, err := ssh.Dial("tcp", net.JoinHostPort(config.Host, fmt.Sprint(config.Port)), sshConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("connect SFTP: %w", err)
	}
	sftpClient, err := sftp.NewClient(sshClient)
	if err != nil {
		sshClient.Close()
		return nil, nil, fmt.Errorf("start SFTP session: %w", err)
	}
	return sshClient, sftpClient, nil
}

func Test(config Config) error {
	if err := config.Normalize(); err != nil {
		return err
	}
	sshClient, client, err := connect(config)
	if err != nil {
		return err
	}
	defer sshClient.Close()
	defer client.Close()
	_, err = client.Stat(config.RemotePath)
	if err != nil {
		return fmt.Errorf("access SFTP target directory: %w", err)
	}
	return nil
}

func Upload(config Config, localPath string) error {
	if err := config.Normalize(); err != nil {
		return err
	}
	sshClient, client, err := connect(config)
	if err != nil {
		return err
	}
	defer sshClient.Close()
	defer client.Close()
	local, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("open local backup: %w", err)
	}
	defer local.Close()
	info, err := local.Stat()
	if err != nil {
		return err
	}
	remoteDir := path.Clean(config.RemotePath)
	if err := client.MkdirAll(remoteDir); err != nil {
		return fmt.Errorf("create SFTP target directory: %w", err)
	}
	remotePath := path.Join(remoteDir, info.Name())
	temporary := remotePath + ".partial"
	remote, err := client.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("create remote backup: %w", err)
	}
	_, copyErr := io.Copy(remote, local)
	closeErr := remote.Close()
	if copyErr != nil {
		_ = client.Remove(temporary)
		return fmt.Errorf("upload backup: %w", copyErr)
	}
	if closeErr != nil {
		_ = client.Remove(temporary)
		return fmt.Errorf("close remote backup: %w", closeErr)
	}
	_ = client.Chmod(temporary, 0o600)
	if _, err := client.Stat(remotePath); err == nil {
		_ = client.Remove(temporary)
		return errors.New("remote backup already exists")
	}
	if err := client.Rename(temporary, remotePath); err != nil {
		_ = client.Remove(temporary)
		return fmt.Errorf("publish remote backup: %w", err)
	}
	remoteInfo, err := client.Stat(remotePath)
	if err != nil || remoteInfo.Size() != info.Size() {
		return errors.New("remote backup size verification failed")
	}
	return nil
}
