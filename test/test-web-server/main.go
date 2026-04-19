package main

import (
	"context"
	"flag"
	"log"
	"os"

	"clm/internal/testtarget"
)

func main() {
	addr := flag.String("addr", ":14333", "listen address")
	cert := flag.String("cert", "certs/web.crt", "server certificate path")
	key := flag.String("key", "certs/web.key", "server private key path")
	flag.Parse()

	logger := log.New(os.Stdout, "[test-web] ", log.LstdFlags)
	if err := testtarget.Run(context.Background(), testtarget.Options{
		Addr:     *addr,
		CertPath: *cert,
		KeyPath:  *key,
		Logger:   logger,
	}); err != nil {
		logger.Fatal(err)
	}
}
