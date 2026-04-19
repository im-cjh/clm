package testtarget

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
)

type Options struct {
	Addr         string
	CertPath     string
	KeyPath      string
	ClientCAPath string
	RequireMTLS  bool
	Logger       *log.Logger
}

type certStore struct {
	cert atomic.Value
}

func Run(ctx context.Context, opts Options) error {
	if opts.Logger == nil {
		opts.Logger = log.New(os.Stdout, "", log.LstdFlags)
	}

	store := &certStore{}
	if err := store.Reload(opts.CertPath, opts.KeyPath); err != nil {
		return err
	}

	tlsConfig := &tls.Config{
		MinVersion: tls.VersionTLS12,
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			cert, ok := store.cert.Load().(*tls.Certificate)
			if !ok || cert == nil {
				return nil, fmt.Errorf("certificate is not loaded")
			}
			return cert, nil
		},
	}

	if opts.RequireMTLS {
		clientCAPool, err := loadCAPool(opts.ClientCAPath)
		if err != nil {
			return err
		}
		tlsConfig.ClientAuth = tls.RequireAndVerifyClientCert
		tlsConfig.ClientCAs = clientCAPool
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if opts.RequireMTLS && len(r.TLS.PeerCertificates) == 0 {
			http.Error(w, "missing client certificate", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok\n"))
	})

	server := &http.Server{
		Addr:              opts.Addr,
		Handler:           mux,
		TLSConfig:         tlsConfig,
		ReadHeaderTimeout: 5 * time.Second,
	}

	reloadSignals := make(chan os.Signal, 1)
	signal.Notify(reloadSignals, syscall.SIGHUP)
	defer signal.Stop(reloadSignals)

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-reloadSignals:
				if err := store.Reload(opts.CertPath, opts.KeyPath); err != nil {
					opts.Logger.Printf("reload failed: %v", err)
					continue
				}
				opts.Logger.Printf("reloaded certificate from %s and %s", opts.CertPath, opts.KeyPath)
			}
		}
	}()

	errs := make(chan error, 1)
	go func() {
		opts.Logger.Printf("listening on https://%s", opts.Addr)
		errs <- server.ListenAndServeTLS("", "")
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return nil
	case err := <-errs:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}

func (s *certStore) Reload(certPath, keyPath string) error {
	cert, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return fmt.Errorf("load server certificate: %w", err)
	}
	s.cert.Store(&cert)
	return nil
}

func loadCAPool(path string) (*x509.CertPool, error) {
	if path == "" {
		return nil, fmt.Errorf("client CA path is required when mTLS is enabled")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read client CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(raw) {
		return nil, fmt.Errorf("parse client CA: no certificates found")
	}
	return pool, nil
}
