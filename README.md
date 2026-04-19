# CLM MVP

Minimal CLI tool for certificate generation, SSH deployment, reload, and TLS verification.

## Usage

```bash
go run . deploy --config config.example.yaml
```

## Configuration

See `config.example.yaml` for the supported YAML structure.

## Test Targets

This repository includes small TLS servers for MVP deployment tests.

Generate initial test certificates:

```bash
go run ./cmd/test-certgen -out certs
```

Run a normal HTTPS test server:

```bash
go run ./cmd/test-web-server -addr :14333 -cert certs/web.crt -key certs/web.key
```

Run an mTLS test server:

```bash
go run ./cmd/test-mtls-server -addr :15443 -cert certs/mtls.crt -key certs/mtls.key -client-ca certs/client-ca.crt
```

Both test servers reload their server certificate and key when they receive `SIGHUP`.
For mTLS verification, set `verify.client_cert_path` and `verify.client_key_path` in the CLM config.
