package verify

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"net"
	"os"

	"clm/internal/config"
)

type Result struct {
	Fingerprint string
}

func TLS(ctx context.Context, target config.Target) (Result, error) {
	address := net.JoinHostPort(target.Verify.Host, fmt.Sprintf("%d", target.Verify.Port))
	dialer := &net.Dialer{}
	serverName := target.Verify.ServerName
	if serverName == "" {
		serverName = target.Verify.Host
	}

	tlsConfig := &tls.Config{
		ServerName:         serverName,
		InsecureSkipVerify: target.Verify.InsecureSkipVerify,
	}
	if target.Verify.CACertPath != "" {
		pool, err := loadCAPool(target.Verify.CACertPath)
		if err != nil {
			return Result{}, err
		}
		tlsConfig.RootCAs = pool
	}
	if target.Verify.ClientCertPath != "" {
		cert, err := tls.LoadX509KeyPair(target.Verify.ClientCertPath, target.Verify.ClientKeyPath)
		if err != nil {
			return Result{}, fmt.Errorf("load verify client certificate: %w", err)
		}
		tlsConfig.Certificates = []tls.Certificate{cert}
	}

	rawConn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return Result{}, fmt.Errorf("tls tcp dial: %w", err)
	}

	conn := tls.Client(rawConn, tlsConfig)
	defer conn.Close()

	if err := conn.HandshakeContext(ctx); err != nil {
		return Result{}, fmt.Errorf("tls handshake: %w", err)
	}

	state := conn.ConnectionState()
	if len(state.PeerCertificates) == 0 {
		return Result{}, fmt.Errorf("no peer certificate presented")
	}

	sum := sha256.Sum256(state.PeerCertificates[0].Raw)
	return Result{Fingerprint: hex.EncodeToString(sum[:])}, nil
}

func loadCAPool(path string) (*x509.CertPool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read verify CA certificate: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(raw) {
		return nil, fmt.Errorf("parse verify CA certificate: no certificates found")
	}
	return pool, nil
}
