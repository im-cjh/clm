# CLM MVP Requirements (Stage 1~2)

## 1. Goal

Implement a minimal CLM (Certificate Lifecycle Management) tool that:

1. Generates a TLS certificate
2. Transfers certificate files to remote servers
3. Applies the certificate to target services
4. Triggers reload of target processes (generic TLS-enabled services)
5. Verifies the applied certificate via TLS connection
6. Supports multiple targets using YAML configuration

---

## 2. Scope

### Included

* CLI-based tool
* YAML-based target configuration
* SSH-based file transfer and remote command execution
* TLS verification (certificate validation)

### Excluded

* UI / Web interface
* Agent-based deployment
* External CA integration (use self-signed certificates)
* Scheduling / automation
* Plugin architecture (future)

---

## 3. Technology Stack

* Language: **Go**
* Output: single binary executable
* Target OS: Linux

---

## 4. Input

### 4.1 CLI Input

```bash
clm deploy --config config.yaml
```

---

### 4.2 YAML Configuration

```yaml
targets:
  - name: service-1
    host: 192.168.0.10
    port: 22
    user: owl
    ssh_key: /path/to/id_rsa

    tls:
      local_cert_path: ./certs/server.crt
      local_key_path: ./certs/server.key
      remote_cert_path: /opt/service/tls/server.crt
      remote_key_path: /opt/service/tls/server.key

    reload:
      type: signal
      signal: SIGHUP
      process_name: myservice

    verify:
      type: tls
      host: 192.168.0.10
      port: 14333
```

---

## 5. Functional Requirements

### 5.1 Certificate Generation

* Generate self-signed certificate
* Output files:

  * server.crt
  * server.key

---

### 5.2 File Transfer

* Connect via SSH
* Copy certificate and key files to remote paths
* Overwrite existing files
* Set permissions:

  * key file must be `600`

---

### 5.3 Reload Mechanism

Must support multiple reload types:

#### 1) Signal-based

```bash
kill -HUP $(pidof <process_name>)
```

#### 2) Command execution

```bash
systemctl restart <service>
```

#### 3) (Future) HTTP-based reload

---

### 5.4 Verification

#### TLS Verification

* Connect to target host using TLS
* Extract certificate
* Validate:

  * connection success
  * certificate has changed (fingerprint or timestamp)

---

## 6. Execution Flow

```text
for each target:
    generate certificate
    connect via SSH
    copy certificate files
    set file permissions
    execute reload
    verify TLS certificate
```

---

## 7. Non-Functional Requirements

* Must support multiple targets
* Failure must be isolated per target
* Must log each step clearly
* Timeout required for:

  * SSH connection
  * reload execution
  * TLS verification

---

## 8. Error Handling

* SSH connection failure → skip target
* file transfer failure → abort target
* reload failure → abort target
* verification failure → mark as failed

---

## 9. Output

### Success

```
[OK] service-1 deployed successfully
```

### Failure

```
[FAIL] service-1: TLS verification failed
```

---

## 10. Constraints

* Must be implemented in Go
* Must be CLI-based
* Must run on Linux
* Avoid heavy external dependencies

---

## 11. Design Principles

* Must support **generic TLS-enabled services**
* Must not be tied to a specific product (e.g., KMS only)
* Reload mechanism must be configurable
* Logic must be driven by YAML configuration

---

## 12. Future Extensions (Out of Scope)

* Agent-based deployment
* Certificate auto-renewal scheduling
* Rollback support
* Plugin system
* Multi-environment grouping (prod/dev)

