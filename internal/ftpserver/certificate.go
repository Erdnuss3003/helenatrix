package ftpserver

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type CertificateInfo struct {
	Configured  bool      `json:"configured"`
	Subject     string    `json:"subject,omitempty"`
	Issuer      string    `json:"issuer,omitempty"`
	DNSNames    []string  `json:"dnsNames,omitempty"`
	IPAddresses []string  `json:"ipAddresses,omitempty"`
	NotBefore   time.Time `json:"notBefore,omitempty"`
	NotAfter    time.Time `json:"notAfter,omitempty"`
	Fingerprint string    `json:"sha256Fingerprint,omitempty"`
	SelfSigned  bool      `json:"selfSigned,omitempty"`
}

// EnsureInitialTLS runs before the listeners start. Never replace configured
// credentials or regenerate a missing half of an existing key pair.
func EnsureInitialTLS(configPath string, c *Config, serverIP string) error {
	if c.TLSMode == TLSDisabled || c.CertificatePath != "" || c.PrivateKeyPath != "" {
		return nil
	}
	dir, err := filepath.Abs(filepath.Join(filepath.Dir(configPath), "ftp-tls"))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	cert, key := filepath.Join(dir, "ftp.crt"), filepath.Join(dir, "ftp.key")
	_, certErr := os.Lstat(cert)
	_, keyErr := os.Lstat(key)
	if os.IsNotExist(certErr) && os.IsNotExist(keyErr) {
		names := []string{"localhost", "127.0.0.1"}
		for _, raw := range []string{serverIP, c.ListenAddress, c.PublicHost} {
			if ip := net.ParseIP(raw); ip != nil && !ip.IsUnspecified() {
				names = append(names, ip.String())
			}
		}
		if _, err := GenerateSelfSignedCertificate(cert, key, names, 365); err != nil {
			return err
		}
	} else if _, err := tls.LoadX509KeyPair(cert, key); err != nil {
		return err
	}
	next := *c
	next.CertificatePath, next.PrivateKeyPath = cert, key
	if err := SaveConfig(configPath, next); err != nil {
		return err
	}
	*c = next
	return nil
}

func GenerateSelfSignedCertificate(certPath, keyPath string, names []string, validDays int) (CertificateInfo, error) {
	if validDays < 1 || validDays > 825 {
		return CertificateInfo{}, errors.New("FTP certificate validity must be between 1 and 825 days")
	}
	dnsNames, ipAddresses, commonName, err := normalizeCertificateNames(names)
	if err != nil {
		return CertificateInfo{}, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return CertificateInfo{}, err
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return CertificateInfo{}, err
	}
	now := time.Now().UTC()
	template := x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: commonName, Organization: []string{"Helenatrix"}}, NotBefore: now.Add(-5 * time.Minute), NotAfter: now.AddDate(0, 0, validDays), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, DNSNames: dnsNames, IPAddresses: ipAddresses, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		return CertificateInfo{}, err
	}
	privateDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return CertificateInfo{}, err
	}
	certificatePEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER})
	if err = InstallCertificate(certPath, keyPath, certificatePEM, keyPEM); err != nil {
		return CertificateInfo{}, err
	}
	return InspectCertificate(certPath)
}

func InstallCertificate(certPath, keyPath string, certificatePEM, keyPEM []byte) error {
	if len(certificatePEM) == 0 || len(certificatePEM) > 1<<20 || len(keyPEM) == 0 || len(keyPEM) > 1<<20 {
		return errors.New("FTP certificate or private key has an invalid size")
	}
	pair, err := tls.X509KeyPair(certificatePEM, keyPEM)
	if err != nil {
		return errors.New("FTP certificate and private key do not form a valid pair")
	}
	if len(pair.Certificate) == 0 {
		return errors.New("FTP certificate is empty")
	}
	certificate, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return errors.New("FTP certificate cannot be parsed")
	}
	if time.Now().After(certificate.NotAfter) {
		return errors.New("FTP certificate has expired")
	}
	if time.Now().Add(5 * time.Minute).Before(certificate.NotBefore) {
		return errors.New("FTP certificate is not valid yet")
	}
	if err = writeFileAtomically(keyPath, keyPEM, 0600); err != nil {
		return err
	}
	return writeFileAtomically(certPath, certificatePEM, 0644)
}

func InspectCertificate(certPath string) (CertificateInfo, error) {
	if strings.TrimSpace(certPath) == "" {
		return CertificateInfo{}, nil
	}
	data, err := os.ReadFile(certPath)
	if os.IsNotExist(err) {
		return CertificateInfo{}, nil
	}
	if err != nil {
		return CertificateInfo{}, err
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return CertificateInfo{}, errors.New("FTP certificate file is not valid PEM")
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return CertificateInfo{}, err
	}
	fingerprint := sha256.Sum256(certificate.Raw)
	ips := make([]string, len(certificate.IPAddresses))
	for index, ip := range certificate.IPAddresses {
		ips[index] = ip.String()
	}
	return CertificateInfo{Configured: true, Subject: certificate.Subject.String(), Issuer: certificate.Issuer.String(), DNSNames: certificate.DNSNames, IPAddresses: ips, NotBefore: certificate.NotBefore, NotAfter: certificate.NotAfter, Fingerprint: strings.ToUpper(hex.EncodeToString(fingerprint[:])), SelfSigned: certificate.Subject.String() == certificate.Issuer.String()}, nil
}

func normalizeCertificateNames(names []string) ([]string, []net.IP, string, error) {
	var dns []string
	var ips []net.IP
	seen := map[string]bool{}
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		if ip := net.ParseIP(name); ip != nil {
			ips = append(ips, ip)
			continue
		}
		if len(name) > 253 || strings.ContainsAny(name, " /\\") || !strings.Contains(name, ".") && !strings.EqualFold(name, "localhost") {
			return nil, nil, "", errors.New("FTP certificate names must be IP addresses, localhost, or DNS names")
		}
		dns = append(dns, strings.ToLower(name))
	}
	if len(dns) == 0 && len(ips) == 0 {
		return nil, nil, "", errors.New("at least one FTP certificate name is required")
	}
	commonName := "localhost"
	if len(dns) > 0 {
		commonName = dns[0]
	} else {
		commonName = ips[0].String()
	}
	return dns, ips, commonName, nil
}
