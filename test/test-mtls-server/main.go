package main

import (
	"context"
	"flag"
	"log"
	"os"

	"clm/internal/testtarget"
)

func main() {
	addr := flag.String("addr", ":15443", "listen address")
	cert := flag.String("cert", "certs/mtls.crt", "server certificate path")
	key := flag.String("key", "certs/mtls.key", "server private key path")
	clientCA := flag.String("client-ca", "certs/client-ca.crt", "CA certificate used to verify client certificates")
	flag.Parse()

	logger := log.New(os.Stdout, "[test-mtls] ", log.LstdFlags)
	if err := testtarget.Run(context.Background(), testtarget.Options{
		Addr:         *addr,
		CertPath:     *cert,
		KeyPath:      *key,
		ClientCAPath: *clientCA,
		RequireMTLS:  true,
		Logger:       logger,
	}); err != nil {
		logger.Fatal(err)
	}
}
