package ftpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	TLSDisabled = "disabled"
	TLSOptional = "optional"
	TLSRequired = "required"
)

type Config struct {
	Enabled            bool          `json:"enabled" yaml:"enabled"`
	ListenAddress      string        `json:"listenAddress" yaml:"listenAddress"`
	Port               int           `json:"port" yaml:"port"`
	PassivePortStart   int           `json:"passivePortStart" yaml:"passivePortStart"`
	PassivePortEnd     int           `json:"passivePortEnd" yaml:"passivePortEnd"`
	PublicHost         string        `json:"publicHost" yaml:"publicHost"`
	TLSMode            string        `json:"tlsMode" yaml:"tlsMode"`
	CertificatePath    string        `json:"certificatePath" yaml:"certificatePath"`
	PrivateKeyPath     string        `json:"privateKeyPath" yaml:"privateKeyPath"`
	MaxConnections     int           `json:"maxConnections" yaml:"maxConnections"`
	MaxFileSizeMib     int64         `json:"maxFileSizeMib" yaml:"maxFileSizeMib"`
	IdleTimeout        time.Duration `json:"-" yaml:"-"`
	IdleSeconds        int           `json:"idleSeconds" yaml:"idleSeconds"`
	ConnectionSeconds  int           `json:"connectionSeconds" yaml:"connectionSeconds"`
	LoginMaxAttempts   int           `json:"loginMaxAttempts" yaml:"loginMaxAttempts"`
	LoginWindowSeconds int           `json:"loginWindowSeconds" yaml:"loginWindowSeconds"`
	LoginBlockSeconds  int           `json:"loginBlockSeconds" yaml:"loginBlockSeconds"`
}

func DefaultConfig() Config {
	return Config{ListenAddress: "0.0.0.0", Port: 21, PassivePortStart: 50000, PassivePortEnd: 50100, TLSMode: TLSRequired, MaxConnections: 100, MaxFileSizeMib: 1024, IdleSeconds: 300, ConnectionSeconds: 30, LoginMaxAttempts: 5, LoginWindowSeconds: 300, LoginBlockSeconds: 900}
}

func (c Config) Normalize() (Config, error) {
	c.ListenAddress = strings.TrimSpace(c.ListenAddress)
	if c.ListenAddress == "" {
		c.ListenAddress = "0.0.0.0"
	}
	if net.ParseIP(c.ListenAddress) == nil && !strings.EqualFold(c.ListenAddress, "localhost") {
		return Config{}, errors.New("FTP listen address must be an IP address or localhost")
	}
	if c.Port == 0 {
		c.Port = 21
	}
	if c.Port < 1 || c.Port > 65535 {
		return Config{}, errors.New("FTP port must be between 1 and 65535")
	}
	if c.PassivePortStart == 0 {
		c.PassivePortStart = 50000
	}
	if c.PassivePortEnd == 0 {
		c.PassivePortEnd = 50100
	}
	if c.PassivePortStart < 1 || c.PassivePortEnd > 65535 || c.PassivePortStart > c.PassivePortEnd {
		return Config{}, errors.New("FTP passive port range is invalid")
	}
	if c.Port >= c.PassivePortStart && c.Port <= c.PassivePortEnd {
		return Config{}, errors.New("FTP control port must not be inside the passive port range")
	}
	c.PublicHost = strings.TrimSpace(c.PublicHost)
	if c.PublicHost != "" && net.ParseIP(c.PublicHost) == nil {
		return Config{}, errors.New("FTP public host must be an IP address")
	}
	c.TLSMode = strings.ToLower(strings.TrimSpace(c.TLSMode))
	if c.TLSMode == "" {
		c.TLSMode = TLSRequired
	}
	if c.TLSMode != TLSDisabled && c.TLSMode != TLSOptional && c.TLSMode != TLSRequired {
		return Config{}, errors.New("FTP TLS mode must be disabled, optional, or required")
	}
	c.CertificatePath = strings.TrimSpace(c.CertificatePath)
	c.PrivateKeyPath = strings.TrimSpace(c.PrivateKeyPath)
	if c.Enabled && c.TLSMode != TLSDisabled {
		if c.CertificatePath == "" || c.PrivateKeyPath == "" {
			return Config{}, errors.New("FTP TLS certificate and private key are required")
		}
		if !filepath.IsAbs(c.CertificatePath) || !filepath.IsAbs(c.PrivateKeyPath) {
			return Config{}, errors.New("FTP TLS paths must be absolute")
		}
	}
	if c.MaxConnections == 0 {
		c.MaxConnections = 100
	}
	if c.MaxConnections < 1 || c.MaxConnections > 1000 {
		return Config{}, errors.New("FTP maximum connections must be between 1 and 1000")
	}
	if c.MaxFileSizeMib == 0 {
		c.MaxFileSizeMib = 1024
	}
	if c.MaxFileSizeMib < 1 || c.MaxFileSizeMib > 1048576 {
		return Config{}, errors.New("FTP maximum file size must be between 1 and 1048576 MiB")
	}
	if c.IdleSeconds == 0 {
		c.IdleSeconds = 300
	}
	if c.IdleSeconds < 10 || c.IdleSeconds > 86400 {
		return Config{}, errors.New("FTP idle timeout must be between 10 and 86400 seconds")
	}
	if c.ConnectionSeconds == 0 {
		c.ConnectionSeconds = 30
	}
	if c.ConnectionSeconds < 5 || c.ConnectionSeconds > 300 {
		return Config{}, errors.New("FTP connection timeout must be between 5 and 300 seconds")
	}
	if c.LoginMaxAttempts == 0 {
		c.LoginMaxAttempts = 5
	}
	if c.LoginMaxAttempts < 1 || c.LoginMaxAttempts > 100 {
		return Config{}, errors.New("FTP login maximum attempts must be between 1 and 100")
	}
	if c.LoginWindowSeconds == 0 {
		c.LoginWindowSeconds = 300
	}
	if c.LoginWindowSeconds < 10 || c.LoginWindowSeconds > 86400 {
		return Config{}, errors.New("FTP login window must be between 10 and 86400 seconds")
	}
	if c.LoginBlockSeconds == 0 {
		c.LoginBlockSeconds = 900
	}
	if c.LoginBlockSeconds < 10 || c.LoginBlockSeconds > 604800 {
		return Config{}, errors.New("FTP login block duration must be between 10 and 604800 seconds")
	}
	c.IdleTimeout = time.Duration(c.IdleSeconds) * time.Second
	return c, nil
}

func (c Config) Address() string { return net.JoinHostPort(c.ListenAddress, strconv.Itoa(c.Port)) }

func LoadConfig(filename string) (Config, error) {
	fallback := DefaultConfig()
	data, err := os.ReadFile(filename)
	if errors.Is(err, os.ErrNotExist) {
		return fallback, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read FTP configuration: %w", err)
	}
	var config Config
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&config); err != nil {
		return Config{}, fmt.Errorf("decode FTP configuration: %w", err)
	}
	return config.Normalize()
}
func SaveConfig(filename string, config Config) error {
	normalized, err := config.Normalize()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomically(filename, data, 0600)
}
