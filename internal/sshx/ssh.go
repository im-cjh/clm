package sshx

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"strings"

	"clm/internal/config"

	"golang.org/x/crypto/ssh"
)

type Client struct {
	client *ssh.Client
}

func Dial(ctx context.Context, target config.Target) (*Client, error) {
	signer, err := privateKeySigner(target.SSHKey)
	if err != nil {
		return nil, err
	}

	cfg := &ssh.ClientConfig{
		User:            target.User,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         target.SSHTimeout.Duration,
	}

	addr := net.JoinHostPort(target.Host, fmt.Sprintf("%d", target.Port))
	dialer := net.Dialer{Timeout: target.SSHTimeout.Duration}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("ssh dial %s: %w", target.Name, err)
	}

	cconn, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ssh handshake %s: %w", target.Name, err)
	}

	return &Client{client: ssh.NewClient(cconn, chans, reqs)}, nil
}

func (c *Client) Close() error {
	return c.client.Close()
}

func (c *Client) Run(ctx context.Context, cmd string) error {
	session, err := c.client.NewSession()
	if err != nil {
		return fmt.Errorf("create ssh session: %w", err)
	}
	defer session.Close()

	done := make(chan error, 1)
	go func() {
		done <- session.Run(cmd)
	}()

	select {
	case <-ctx.Done():
		_ = session.Signal(ssh.SIGKILL)
		return fmt.Errorf("remote command timed out: %w", ctx.Err())
	case err := <-done:
		if err != nil {
			return fmt.Errorf("remote command failed: %w", err)
		}
		return nil
	}
}

func (c *Client) UploadFile(ctx context.Context, localPath, remotePath string, perm os.FileMode) error {
	content, err := os.ReadFile(localPath)
	if err != nil {
		return fmt.Errorf("read local file %s: %w", localPath, err)
	}

	dir := path.Dir(remotePath)
	if err := c.Run(ctx, fmt.Sprintf("mkdir -p %s", shellQuote(dir))); err != nil {
		return err
	}

	session, err := c.client.NewSession()
	if err != nil {
		return fmt.Errorf("create sftp-like session: %w", err)
	}
	defer session.Close()

	stdin, err := session.StdinPipe()
	if err != nil {
		return fmt.Errorf("open stdin pipe: %w", err)
	}

	done := make(chan error, 1)
	go func() {
		defer stdin.Close()
		_, copyErr := io.Copy(stdin, bytes.NewReader(content))
		if copyErr != nil {
			done <- copyErr
			return
		}
		done <- nil
	}()

	cmd := fmt.Sprintf("cat > %s && chmod %o %s", shellQuote(remotePath), perm, shellQuote(remotePath))
	if err := session.Start(cmd); err != nil {
		return fmt.Errorf("start remote upload: %w", err)
	}

	select {
	case <-ctx.Done():
		_ = session.Signal(ssh.SIGKILL)
		return fmt.Errorf("upload timed out: %w", ctx.Err())
	case err := <-done:
		if err != nil {
			return fmt.Errorf("stream upload: %w", err)
		}
		if err := session.Wait(); err != nil {
			return fmt.Errorf("complete upload: %w", err)
		}
		return nil
	}
}

func privateKeySigner(keyPath string) (ssh.Signer, error) {
	raw, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read ssh key: %w", err)
	}
	signer, err := ssh.ParsePrivateKey(raw)
	if err != nil {
		return nil, fmt.Errorf("parse ssh key: %w", err)
	}
	return signer, nil
}

func shellQuote(v string) string {
	return "'" + strings.ReplaceAll(v, "'", `'"'"'`) + "'"
}
