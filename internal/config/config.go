package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	defaultSSHTimeout    = 10 * time.Second
	defaultReloadTimeout = 10 * time.Second
	defaultVerifyTimeout = 10 * time.Second
	defaultValidity      = 365 * 24 * time.Hour
)

type Config struct {
	Targets []Target `yaml:"targets"`
}

type Target struct {
	Name          string       `yaml:"name"`
	Host          string       `yaml:"host"`
	Port          int          `yaml:"port"`
	User          string       `yaml:"user"`
	SSHKey        string       `yaml:"ssh_key"`
	SSHTimeout    Duration     `yaml:"ssh_timeout"`
	ReloadTimeout Duration     `yaml:"reload_timeout"`
	VerifyTimeout Duration     `yaml:"verify_timeout"`
	Cert          CertConfig   `yaml:"cert"`
	TLS           TLSFiles     `yaml:"tls"`
	Reload        ReloadConfig `yaml:"reload"`
	Verify        VerifyConfig `yaml:"verify"`
}

type CertConfig struct {
	CommonName  string   `yaml:"common_name"`
	DNSNames    []string `yaml:"dns_names"`
	IPAddresses []string `yaml:"ip_addresses"`
	Validity    Duration `yaml:"validity"`
	OutputDir   string   `yaml:"output_dir"`
}

// local_*: 로컬 머신에 생성하거나 사용할 파일 경로
// remote_*: 원격 머신에서 최종 배치할 경로
// remote_*는 필수로 입력해야 한다.
type TLSFiles struct {
	LocalCertPath  string `yaml:"local_cert_path"`
	LocalKeyPath   string `yaml:"local_key_path"`
	RemoteCertPath string `yaml:"remote_cert_path"`
	RemoteKeyPath  string `yaml:"remote_key_path"`
}

type ReloadConfig struct {
	Type        string `yaml:"type"`
	Signal      string `yaml:"signal"`
	ProcessName string `yaml:"process_name"`
	Command     string `yaml:"command"`
	Service     string `yaml:"service"`
}

type VerifyConfig struct {
	Type               string `yaml:"type"`
	Host               string `yaml:"host"`
	Port               int    `yaml:"port"`
	ServerName         string `yaml:"server_name"`
	CACertPath         string `yaml:"ca_cert_path"`
	ClientCertPath     string `yaml:"client_cert_path"`
	ClientKeyPath      string `yaml:"client_key_path"`
	InsecureSkipVerify bool   `yaml:"insecure_skip_verify"`
}

type Duration struct {
	time.Duration
}

func (d *Duration) UnmarshalYAML(node *yaml.Node) error {
	if node.Value == "" {
		d.Duration = 0
		return nil
	}
	parsed, err := time.ParseDuration(node.Value)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", node.Value, err)
	}
	d.Duration = parsed
	return nil
}

func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}

	if err := cfg.NormalizeAndValidate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c *Config) NormalizeAndValidate() error {
	if len(c.Targets) == 0 {
		return fmt.Errorf("config must contain at least one target")
	}

	for i := range c.Targets {
		t := &c.Targets[i]
		if t.Name == "" {
			return fmt.Errorf("target[%d]: name is required", i)
		}
		if t.Host == "" {
			return fmt.Errorf("target[%d] %q: host is required", i, t.Name)
		}
		if t.Port == 0 {
			t.Port = 22
		}
		if t.User == "" {
			return fmt.Errorf("target %q: user is required", t.Name)
		}
		if t.SSHKey == "" {
			return fmt.Errorf("target %q: ssh_key is required", t.Name)
		}
		if t.SSHTimeout.Duration == 0 {
			t.SSHTimeout.Duration = defaultSSHTimeout
		}
		if t.ReloadTimeout.Duration == 0 {
			t.ReloadTimeout.Duration = defaultReloadTimeout
		}
		if t.VerifyTimeout.Duration == 0 {
			t.VerifyTimeout.Duration = defaultVerifyTimeout
		}
		if t.Cert.Validity.Duration == 0 {
			t.Cert.Validity.Duration = defaultValidity
		}
		if t.Cert.OutputDir == "" {
			t.Cert.OutputDir = "certs"
		}
		if t.Cert.CommonName == "" {
			t.Cert.CommonName = t.Name
		}
		if t.TLS.RemoteCertPath == "" || t.TLS.RemoteKeyPath == "" {
			return fmt.Errorf("target %q: remote TLS paths are required", t.Name)
		}
		if t.Reload.Type == "" {
			return fmt.Errorf("target %q: reload.type is required", t.Name)
		}
		switch t.Reload.Type {
		case "signal":
			if t.Reload.Signal == "" || t.Reload.ProcessName == "" {
				return fmt.Errorf("target %q: signal reload requires signal and process_name", t.Name)
			}
		case "command":
			if t.Reload.Command == "" && t.Reload.Service == "" {
				return fmt.Errorf("target %q: command reload requires command or service", t.Name)
			}
		default:
			return fmt.Errorf("target %q: unsupported reload.type %q", t.Name, t.Reload.Type)
		}
		if t.Verify.Type != "tls" {
			return fmt.Errorf("target %q: verify.type must be tls", t.Name)
		}
		if t.Verify.Host == "" || t.Verify.Port == 0 {
			return fmt.Errorf("target %q: verify.host and verify.port are required", t.Name)
		}
		if (t.Verify.ClientCertPath == "") != (t.Verify.ClientKeyPath == "") {
			return fmt.Errorf("target %q: verify.client_cert_path and verify.client_key_path must be set together", t.Name)
		}
	}

	return nil
}
