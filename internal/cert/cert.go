package cert

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"

	"clm/internal/config"
)

type Files struct {
	CertPath    string
	KeyPath     string
	Fingerprint string
	NotBefore   time.Time
	NotAfter    time.Time
}

func Generate(target config.Target) (Files, error) {
	if err := os.MkdirAll(target.Cert.OutputDir, 0o755); err != nil {
		return Files{}, fmt.Errorf("create cert output dir: %w", err)
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return Files{}, fmt.Errorf("generate private key: %w", err)
	}

	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return Files{}, fmt.Errorf("generate serial number: %w", err)
	}

	now := time.Now().UTC()
	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			CommonName: target.Cert.CommonName,
		},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.Add(target.Cert.Validity.Duration),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              append([]string(nil), target.Cert.DNSNames...),
	}

	for _, rawIP := range target.Cert.IPAddresses {
		ip := net.ParseIP(rawIP)
		if ip == nil {
			return Files{}, fmt.Errorf("invalid IP address %q for target %q", rawIP, target.Name)
		}
		template.IPAddresses = append(template.IPAddresses, ip)
	}

	if len(template.DNSNames) == 0 && len(template.IPAddresses) == 0 {
		if ip := net.ParseIP(target.Verify.Host); ip != nil {
			template.IPAddresses = append(template.IPAddresses, ip)
		} else {
			template.DNSNames = append(template.DNSNames, target.Verify.Host)
		}
	}

	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		return Files{}, fmt.Errorf("create certificate: %w", err)
	}

	certFile := target.TLS.LocalCertPath
	keyFile := target.TLS.LocalKeyPath
	if certFile == "" {
		certFile = filepath.Join(target.Cert.OutputDir, target.Name+".crt")
	}
	if keyFile == "" {
		keyFile = filepath.Join(target.Cert.OutputDir, target.Name+".key")
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})

	if err := os.WriteFile(certFile, certPEM, 0o644); err != nil {
		return Files{}, fmt.Errorf("write certificate: %w", err)
	}
	if err := os.WriteFile(keyFile, keyPEM, 0o600); err != nil {
		return Files{}, fmt.Errorf("write private key: %w", err)
	}

	sum := sha256.Sum256(der)
	return Files{
		CertPath:    certFile,
		KeyPath:     keyFile,
		Fingerprint: hex.EncodeToString(sum[:]),
		NotBefore:   template.NotBefore,
		NotAfter:    template.NotAfter,
	}, nil
}
