package verify

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"net"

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

	rawConn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return Result{}, fmt.Errorf("tls tcp dial: %w", err)
	}

	conn := tls.Client(rawConn, &tls.Config{
		ServerName:         serverName,
		InsecureSkipVerify: target.Verify.InsecureSkipVerify,
	})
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
