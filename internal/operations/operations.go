package operations

import (
	"context"
	"crypto/x509"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

type Config struct {
	TimeCheckEnabled      bool
	TimeServer            string
	TimePort              int
	MaxClockDrift         time.Duration
	DiskWarningPercent    float64
	CertificateWarningAge time.Duration
}

type Service struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Running bool   `json:"running"`
}

type Filesystem struct {
	Path        string  `json:"path"`
	FreeBytes   uint64  `json:"freeBytes"`
	TotalBytes  uint64  `json:"totalBytes"`
	FreePercent float64 `json:"freePercent"`
	Healthy     bool    `json:"healthy"`
	Error       string  `json:"error,omitempty"`
}

type TimeStatus struct {
	Enabled      bool      `json:"enabled"`
	Server       string    `json:"server,omitempty"`
	CheckedAt    time.Time `json:"checkedAt,omitempty"`
	Reference    time.Time `json:"referenceTime,omitempty"`
	OffsetMillis int64     `json:"offsetMillis"`
	Healthy      bool      `json:"healthy"`
	Error        string    `json:"error,omitempty"`
}

type Certificate struct {
	Path          string    `json:"path,omitempty"`
	NotAfter      time.Time `json:"notAfter,omitempty"`
	RemainingDays int       `json:"remainingDays"`
	Healthy       bool      `json:"healthy"`
	Error         string    `json:"error,omitempty"`
}

type Status struct {
	CheckedAt   time.Time    `json:"checkedAt"`
	Healthy     bool         `json:"healthy"`
	Time        TimeStatus   `json:"time"`
	Filesystems []Filesystem `json:"filesystems"`
	Certificate Certificate  `json:"certificate"`
	Services    []Service    `json:"services"`
	Issues      []string     `json:"issues"`
}

type Input struct {
	Config          Config
	Paths           []string
	CertificatePath string
	Services        []Service
}

func Evaluate(ctx context.Context, input Input) Status {
	status := Status{CheckedAt: time.Now().UTC(), Healthy: true, Services: append([]Service(nil), input.Services...)}
	for _, service := range status.Services {
		if service.Enabled && !service.Running {
			status.Issues = append(status.Issues, "service."+service.Name+".down")
		}
	}
	seen := map[string]bool{}
	for _, path := range input.Paths {
		path = strings.TrimSpace(path)
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		filesystem := filesystemStatus(path, input.Config.DiskWarningPercent)
		status.Filesystems = append(status.Filesystems, filesystem)
		if !filesystem.Healthy {
			status.Issues = append(status.Issues, "storage.low-space:"+path)
		}
	}
	status.Certificate = certificateStatus(input.CertificatePath, input.Config.CertificateWarningAge, status.CheckedAt)
	if input.CertificatePath != "" && !status.Certificate.Healthy {
		status.Issues = append(status.Issues, "certificate.expiring")
	}
	status.Time = TimeStatus{Enabled: input.Config.TimeCheckEnabled, Server: input.Config.TimeServer, Healthy: true}
	if input.Config.TimeCheckEnabled {
		status.Time = checkTime(ctx, input.Config, status.CheckedAt)
		if !status.Time.Healthy {
			status.Issues = append(status.Issues, "time.drift")
		}
	}
	status.Healthy = len(status.Issues) == 0
	return status
}

func certificateStatus(path string, warningAge time.Duration, now time.Time) Certificate {
	if strings.TrimSpace(path) == "" {
		return Certificate{Healthy: true}
	}
	result := Certificate{Path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	block, _ := pem.Decode(data)
	if block == nil {
		result.Error = "certificate PEM block not found"
		return result
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.NotAfter = certificate.NotAfter.UTC()
	result.RemainingDays = int(time.Until(certificate.NotAfter).Hours() / 24)
	if !now.IsZero() {
		result.RemainingDays = int(certificate.NotAfter.Sub(now).Hours() / 24)
	}
	result.Healthy = certificate.NotAfter.After(now.Add(warningAge))
	if !result.Healthy {
		result.Error = "certificate is expired or inside the warning period"
	}
	return result
}

func checkTime(ctx context.Context, config Config, local time.Time) TimeStatus {
	result := TimeStatus{Enabled: true, Server: config.TimeServer, CheckedAt: local}
	server := strings.TrimSpace(config.TimeServer)
	if server == "" {
		result.Error = "time server is not configured"
		return result
	}
	port := config.TimePort
	if port == 0 {
		port = 123
	}
	deadline := time.Now().Add(3 * time.Second)
	if value, ok := ctx.Deadline(); ok && value.Before(deadline) {
		deadline = value
	}
	connection, err := net.DialTimeout("udp", net.JoinHostPort(server, fmt.Sprint(port)), time.Until(deadline))
	if err != nil {
		result.Error = err.Error()
		return result
	}
	defer connection.Close()
	_ = connection.SetDeadline(deadline)
	request := make([]byte, 48)
	request[0] = 0x23
	if _, err = connection.Write(request); err != nil {
		result.Error = err.Error()
		return result
	}
	response := make([]byte, 48)
	if _, err = connection.Read(response); err != nil {
		result.Error = err.Error()
		return result
	}
	if len(response) < 48 || response[0]>>3 == 0 {
		result.Error = errors.New("invalid SNTP response").Error()
		return result
	}
	seconds := binary.BigEndian.Uint32(response[40:44])
	fraction := binary.BigEndian.Uint32(response[44:48])
	const ntpEpoch = 2208988800
	if uint64(seconds) < ntpEpoch {
		result.Error = "invalid SNTP timestamp"
		return result
	}
	reference := time.Unix(int64(uint64(seconds)-ntpEpoch), int64((uint64(fraction)*1_000_000_000)>>32)).UTC()
	result.Reference = reference
	result.OffsetMillis = reference.Sub(local).Milliseconds()
	drift := time.Duration(result.OffsetMillis) * time.Millisecond
	if drift < 0 {
		drift = -drift
	}
	result.Healthy = drift <= config.MaxClockDrift
	if !result.Healthy {
		result.Error = "system clock exceeds configured drift threshold"
	}
	return result
}
