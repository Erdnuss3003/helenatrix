package sftpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	Enabled        bool   `json:"enabled" yaml:"enabled"`
	ListenAddress  string `json:"listenAddress" yaml:"listenAddress"`
	Port           int    `json:"port" yaml:"port"`
	HostKeyPath    string `json:"hostKeyPath" yaml:"hostKeyPath"`
	MaxConnections int    `json:"maxConnections" yaml:"maxConnections"`
	IdleSeconds    int    `json:"idleSeconds" yaml:"idleSeconds"`
}

func DefaultConfig() Config {
	return Config{ListenAddress: "0.0.0.0", Port: 2222, HostKeyPath: "/app/config/sftp-host-key", MaxConnections: 100, IdleSeconds: 300}
}
func (c Config) Normalize() (Config, error) {
	c.ListenAddress = strings.TrimSpace(c.ListenAddress)
	if c.ListenAddress == "" {
		c.ListenAddress = "0.0.0.0"
	}
	if net.ParseIP(c.ListenAddress) == nil && !strings.EqualFold(c.ListenAddress, "localhost") {
		return Config{}, errors.New("SFTP listen address must be an IP address or localhost")
	}
	if c.Port == 0 {
		c.Port = DefaultConfig().Port
	}
	if c.Port < 1 || c.Port > 65535 {
		return Config{}, errors.New("SFTP port must be between 1 and 65535")
	}
	c.HostKeyPath = strings.TrimSpace(c.HostKeyPath)
	if c.HostKeyPath == "" {
		c.HostKeyPath = "/app/config/sftp-host-key"
	}
	if c.MaxConnections == 0 {
		c.MaxConnections = 100
	}
	if c.MaxConnections < 1 || c.MaxConnections > 1000 {
		return Config{}, errors.New("SFTP maximum connections must be between 1 and 1000")
	}
	if c.IdleSeconds == 0 {
		c.IdleSeconds = 300
	}
	if c.IdleSeconds < 10 || c.IdleSeconds > 86400 {
		return Config{}, errors.New("SFTP idle timeout must be between 10 and 86400 seconds")
	}
	return c, nil
}
func (c Config) Address() string { return net.JoinHostPort(c.ListenAddress, strconv.Itoa(c.Port)) }
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return DefaultConfig(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read SFTP configuration: %w", err)
	}
	var c Config
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.DisallowUnknownFields()
	if err = d.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("decode SFTP configuration: %w", err)
	}
	return c.Normalize()
}

func SaveConfig(path string, config Config) error {
	normalized, err := config.Normalize()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".sftp-config-*")
	if err != nil {
		return err
	}
	name := temporary.Name()
	defer os.Remove(name)
	if err = temporary.Chmod(0600); err == nil {
		_, err = temporary.Write(data)
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, path)
}
