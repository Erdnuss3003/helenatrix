package syslog

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Enabled  bool   `json:"enabled"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	Facility int    `json:"facility"`
}

type Writer struct {
	mu       sync.RWMutex
	config   Config
	hostname string
	appName  string
}

func New(config Config, appName string) (*Writer, error) {
	config = withDefaults(config)
	if err := Validate(config); err != nil {
		return nil, err
	}
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "localhost"
	}
	if appName == "" {
		appName = "helenatrix"
	}
	return &Writer{config: config, hostname: sanitizeToken(hostname), appName: sanitizeToken(appName)}, nil
}

func withDefaults(config Config) Config {
	if config.Port == 0 {
		config.Port = 514
	}
	if config.Protocol == "" {
		config.Protocol = "udp"
	}
	if config.Facility == 0 {
		config.Facility = 16 // local0
	}
	config.Address = strings.TrimSpace(config.Address)
	config.Protocol = strings.ToLower(strings.TrimSpace(config.Protocol))
	return config
}

func Validate(config Config) error {
	config = withDefaults(config)
	if config.Port < 1 || config.Port > 65535 {
		return errors.New("syslog port must be between 1 and 65535")
	}
	if config.Protocol != "udp" && config.Protocol != "tcp" {
		return errors.New("syslog protocol must be udp or tcp")
	}
	if config.Facility < 0 || config.Facility > 23 {
		return errors.New("syslog facility must be between 0 and 23")
	}
	if config.Enabled {
		if config.Address == "" {
			return errors.New("syslog server address is required when forwarding is enabled")
		}
		if strings.ContainsAny(config.Address, "\r\n\x00") {
			return errors.New("invalid syslog server address")
		}
	}
	return nil
}

func (w *Writer) Configure(config Config) error {
	config = withDefaults(config)
	if err := Validate(config); err != nil {
		return err
	}
	w.mu.Lock()
	w.config = config
	w.mu.Unlock()
	return nil
}

func (w *Writer) Config() Config {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.config
}

func (w *Writer) Write(data []byte) (int, error) {
	config := w.Config()
	if !config.Enabled {
		return len(data), nil
	}
	message := strings.TrimSpace(string(data))
	if message == "" {
		return len(data), nil
	}
	if err := w.send(config, 6, message); err != nil {
		// Logging must never interrupt the TFTP service. Returning success also
		// prevents log.Logger from turning a temporary collector outage into an
		// application failure.
		return len(data), nil
	}
	return len(data), nil
}

func (w *Writer) Test() error {
	config := w.Config()
	if !config.Enabled {
		return errors.New("syslog forwarding is disabled")
	}
	return w.send(config, 6, "syslog connection test successful")
}

func (w *Writer) Warning(message string) error {
	config := w.Config()
	if !config.Enabled {
		return errors.New("syslog forwarding is disabled")
	}
	return w.send(config, 4, message)
}

func (w *Writer) send(config Config, severity int, message string) error {
	address := net.JoinHostPort(config.Address, strconv.Itoa(config.Port))
	connection, err := net.DialTimeout(config.Protocol, address, 2*time.Second)
	if err != nil {
		return fmt.Errorf("connect to syslog server: %w", err)
	}
	defer connection.Close()
	_ = connection.SetWriteDeadline(time.Now().Add(2 * time.Second))
	payload := w.format(config.Facility, severity, message)
	if config.Protocol == "tcp" {
		payload = fmt.Sprintf("%d %s", len(payload), payload)
	}
	if _, err := connection.Write([]byte(payload)); err != nil {
		return fmt.Errorf("write syslog message: %w", err)
	}
	return nil
}

func (w *Writer) format(facility, severity int, message string) string {
	priority := facility*8 + severity
	message = strings.NewReplacer("\r", " ", "\n", " ", "\x00", "").Replace(message)
	return fmt.Sprintf("<%d>1 %s %s %s %d - - %s", priority, time.Now().UTC().Format(time.RFC3339Nano), w.hostname, w.appName, os.Getpid(), message)
}

func sanitizeToken(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Map(func(character rune) rune {
		if character <= 32 || character == 127 {
			return '-'
		}
		return character
	}, value)
	if value == "" {
		return "-"
	}
	return value
}
