package deploy

// Runner는 설정 파일에 정의된 여러 타겟에 대해 인증서를 생성, 업로드, 리로드, 검증하는 역할

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"clm/internal/cert"
	"clm/internal/config"
	"clm/internal/sshx"
	"clm/internal/verify"
)

type Runner struct {
	cfg    config.Config
	logger *log.Logger
}

// Summary는 배포 결과 요약 정보를 담는 구조체
type Summary struct {
	Total  int
	Failed int
}

// cli.go에서 summary.Failed > 0 체크했던 이유
func NewRunner(configPath string) (*Runner, error) {
	//유효성 검증
	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, err
	}

	// Runner가 만들어졌다는 건 적어도 설정은 유효하다는 뜻
	return &Runner{
		cfg:    cfg,
		logger: log.New(os.Stdout, "", 0),
	}, nil
}

func (r *Runner) Run(ctx context.Context) (Summary, error) {
	//총 타겟 수 기록
	summary := Summary{Total: len(r.cfg.Targets)}

	//설정 파일에 있는 모든 타겟에 대해 runTarget() 실행, 나중에 병렬 처리해보기
	for _, target := range r.cfg.Targets {
		if err := r.runTarget(ctx, target); err != nil {
			summary.Failed++
			r.logger.Printf("[FAIL] %s: %v", target.Name, err)
			continue
		}
		r.logger.Printf("[OK] %s deployed successfully", target.Name)
	}
	//전체 루프 자체는 정상적으로 끝났지만, 타겟 중 일부가 실패했는지 여부는 summary.Failed로 판단
	//개별 실패는 summary에 담고, 전체 함수는 끝까지 돌면 nil 반환
	return summary, nil
}

// 타겟 하나를 배포
func (r *Runner) runTarget(ctx context.Context, target config.Target) error {

	//1. 인증서 생성
	//target 설정을 보고 인증서, 키, fingerprint이 담긴 files 구조체 반환
	//여기서 실패하면 해당 타겟은 바로 종료
	r.logger.Printf("[%s] generating certificate", target.Name)
	files, err := cert.Generate(target)
	if err != nil {
		return err
	}

	//2. SSH 연결
	r.logger.Printf("[%s] connecting via ssh", target.Name)

	sshClient, err := sshx.Dial(ctx, target)
	if err != nil {
		return err
	}
	//함수가 끝날 때 반드시 sshClient.Close()가 호출되도록 defer로 예약
	//중간에 에러가 발생하더라도 연결 정리는 하겠다.
	defer sshClient.Close()

	//3. SSH timout context 설정
	//원래 ctx가 있었는데 SSH 전용 timeout을 덧씌운다.
	//SSH 관련 작업은 너무 오래 걸리면 끊도록 유도2.300000000000
	sshCtx, cancelSSH := context.WithTimeout(ctx, target.SSHTimeout.Duration)
	defer cancelSSH()

	//4. 인증서 업로드
	// 0o644는 소유자는 읽기/쓰기, 그룹과 다른 사용자는 읽기 권한만 주겠다는 의미
	// 0o는 8진수 표기
	r.logger.Printf("[%s] uploading certificate to %s", target.Name, target.TLS.RemoteCertPath)
	if err := sshClient.UploadFile(sshCtx, files.CertPath, target.TLS.RemoteCertPath, 0o644); err != nil {
		return err
	}

	//개인키 업로드
	r.logger.Printf("[%s] uploading private key to %s", target.Name, target.TLS.RemoteKeyPath)
	if err := sshClient.UploadFile(sshCtx, files.KeyPath, target.TLS.RemoteKeyPath, 0o600); err != nil {
		return err
	}

	//5. reload timeout 생성
	//reload 작업 전용 timeout을 따로 만든다.
	//같은 ctx를 계속 쓰지 않고, 단계별 timeout을 새로 만들어서 덧씌우는 방식으로 유연하게 제어
	reloadCtx, cancelReload := context.WithTimeout(ctx, target.ReloadTimeout.Duration)
	defer cancelReload()

	//6. reload 실행
	//서비스가 새 인증서를 읽도록 원격으로 실행
	//실제 명령 문자열은 reloadCommand(target)에서 만들어진다.
	r.logger.Printf("[%s] reloading target", target.Name)
	if err := sshClient.Run(reloadCtx, reloadCommand(target)); err != nil {
		return err
	}

	//7., verify timeout 생성
	//마지막 검증 단계용 timeout
	verifyCtx, cancelVerify := context.WithTimeout(ctx, target.VerifyTimeout.Duration)
	defer cancelVerify()

	//8. TLS 검증
	//실제 대상 서비스에 TLS로 연결해서 인증서 지문이 우리가 생성한 인증서와 일치하는지 확인
	r.logger.Printf("[%s] verifying tls certificate on %s:%d", target.Name, target.Verify.Host, target.Verify.Port)
	result, err := verify.TLS(verifyCtx, target)
	if err != nil {
		return err
	}

	//대소문자 차이를 무시하교 비교
	if strings.EqualFold(result.Fingerprint, files.Fingerprint) {
		return nil
	}

	//인증서도 올렸고, reload도 했는데, 실제 서비스는 아직 새 인증서를 안 쓰고 있을 수 있다.
	return fmt.Errorf("tls verification failed: remote fingerprint %s does not match generated certificate %s", result.Fingerprint, files.Fingerprint)
}

// reload를 어떤 방식으로 할지 결정하는 함수
func reloadCommand(target config.Target) string {
	switch target.Reload.Type {
	case "signal":
		return fmt.Sprintf("kill -%s $(pidof %s)", target.Reload.Signal, shellEscapeWord(target.Reload.ProcessName))

	//command라면 2가지 형태
	//사용자가 reload.Command을 명시적으로 설정한 경우: 그걸 그대로 쓴다
	//그렇지 않고, reload.Service만 설정한 경우: systemctl restart 서비스 이름
	case "command":
		if target.Reload.Command != "" {
			return target.Reload.Command
		}
		return fmt.Sprintf("systemctl restart %s", shellEscapeWord(target.Reload.Service))
	default:
		return "false"
	}
}

// 쉘 명령에 들어갈 문자열을 단순하게 정리
// 예를 들어 공백을 \로 이스케이프하거나, 작은따옴표 제거
// 아직 완전하지 않으니 개선 필요
func shellEscapeWord(v string) string {
	replacer := strings.NewReplacer(
		"'", "",
		" ", "\\ ",
		"\t", "\\\t",
		"\n", "",
	)
	return replacer.Replace(v)
}

// time 패키지가 사용되지 않아서 임시로 추가한 코드, 나중에 제거할 예정
var _ = time.Second
