# CLM 인수인계

## 1. 프로젝트 한 줄 설명

이 프로젝트는 YAML 설정을 읽어 대상 서버별로 인증서를 생성하고, SSH로 업로드하고, 원격 reload를 수행한 뒤, TLS 핸드셰이크로 반영 여부를 검증하는 최소 기능의 CLM MVP입니다.

실행 진입점:

```bash
go run . deploy --config config.example.yaml
```

빌드 확인:

```bash
env GOCACHE=/tmp/clm-go-cache go build ./...
```

## 2. 현재 코드 구조

- `main.go`
  - CLI 엔트리포인트입니다.
- `internal/cli/cli.go`
  - 현재 `deploy` 명령 하나만 지원합니다.
- `internal/config/config.go`
  - YAML 로딩, 기본값 주입, 설정 검증을 담당합니다.
- `internal/deploy/runner.go`
  - 대상별 전체 배포 오케스트레이션을 담당합니다.
- `internal/cert/cert.go`
  - self-signed 인증서와 개인키를 생성하고 파일로 저장합니다.
- `internal/sshx/ssh.go`
  - SSH 접속, 원격 명령 실행, 파일 업로드를 담당합니다.
- `internal/verify/tls.go`
  - TLS 연결 후 서버 인증서 fingerprint를 추출합니다.
- `config.example.yaml`
  - 현재 지원하는 설정 예시입니다.
- `task.md`
  - 처음 구현할 때의 요구사항 메모입니다.

## 3. 실제 실행 흐름

`deploy.Run()` 기준으로 대상 하나당 아래 순서로 동작합니다.

1. `config.Load()`로 YAML을 읽고 검증합니다.
2. `cert.Generate()`로 새 self-signed 인증서를 로컬에 생성합니다.
3. `sshx.Dial()`로 대상 서버에 SSH 연결합니다.
4. `UploadFile()`로 인증서와 키를 원격 경로에 복사합니다.
5. `reloadCommand()` 결과를 원격에서 실행합니다.
6. `verify.TLS()`로 대상 포트에 TLS 접속합니다.
7. 원격 leaf certificate fingerprint와 방금 생성한 인증서 fingerprint를 비교합니다.

성공 시:

```text
[OK] <target> deployed successfully
```

실패 시:

```text
[FAIL] <target>: <reason>
```

중요한 점은 여러 타깃 중 하나가 실패해도 전체 루프는 계속 돈다는 것입니다. 마지막에 실패 건수가 있으면 프로세스는 에러 종료합니다.

## 4. 설정 스키마 요약

최상위 키는 `targets` 배열 하나입니다.

주요 필드:

- SSH
  - `name`, `host`, `port`, `user`, `ssh_key`
- timeout
  - `ssh_timeout`, `reload_timeout`, `verify_timeout`
- cert
  - `common_name`, `dns_names`, `ip_addresses`, `validity`, `output_dir`
- tls
  - `local_cert_path`, `local_key_path`, `remote_cert_path`, `remote_key_path`
- reload
  - `type`: `signal` 또는 `command`
  - `signal` + `process_name`, 또는 `command`/`service`
- verify
  - 현재 `type: tls`만 지원
  - `host`, `port`, `server_name`, `insecure_skip_verify`

기본값:

- SSH 포트: `22`
- 각 timeout: `10s`
- 인증서 유효기간: `365d`가 아니라 Go duration 기준 `365 * 24h`
- `cert.output_dir`: `certs`
- `cert.common_name`: 타깃 이름

## 5. 구현 완료 범위

현재 구현된 것:

- 단일 바이너리 CLI
- YAML 기반 다중 타깃 처리
- 타깃별 self-signed 인증서 생성
- SSH private key 기반 접속
- 원격 파일 업로드 및 권한 설정
- signal 기반 reload
- command/systemctl 기반 reload
- TLS 연결 후 fingerprint 비교 검증
- 타깃별 실패 격리

아직 없는 것:

- 테스트 코드
- 롤백
- 기존 인증서 백업
- host key 검증
- CA 연동
- HTTP reload
- 병렬 배포
- 구조화된 로그
- 배포 결과 상세 리포트

## 6. 이어서 개발할 때 가장 중요한 주의점

### 6.1 Host key 검증이 꺼져 있습니다

`internal/sshx/ssh.go`에서 `ssh.InsecureIgnoreHostKey()`를 사용합니다.

MVP로는 빠르지만 실제 운영 용도로는 위험합니다. known_hosts 검증 또는 pinned host key 지원이 우선순위가 높습니다.

### 6.2 self-signed 인증서라서 검증 설정에 따라 실패할 수 있습니다

현재 검증은 fingerprint 비교가 핵심입니다. 다만 TLS 핸드셰이크 자체는 기본 검증도 수행하므로, self-signed 환경에서는 `verify.insecure_skip_verify: true`가 필요할 수 있습니다.

즉, 현재 검증의 목적은 “새 인증서 반영 여부 확인”이지 “신뢰 체인 검증 완성”은 아닙니다.

### 6.3 reload 명령 escaping이 단순합니다

`reloadCommand()`의 `shellEscapeWord()`는 최소 수준 처리만 합니다.

- `signal` 경로는 `process_name`과 `service`를 완전한 셸 안전 문자열로 다루지 않습니다.
- 사용자가 복잡한 명령을 넣는 경우 `reload.command`는 그대로 실행됩니다.

운영 환경까지 생각하면 원격 명령 조합 방식을 더 안전하게 바꾸는 게 좋습니다.

### 6.4 업로드는 SCP/SFTP가 아니라 표준입력 스트리밍 방식입니다

`UploadFile()`은 원격에서 `cat > file && chmod ...` 형태로 동작합니다.

장점:

- 구현이 단순합니다.

단점:

- 원자적 교체가 아닙니다.
- 대용량 파일이나 장애 상황에서 중간 상태가 생길 수 있습니다.

개선하려면 임시 파일 업로드 후 `mv`로 교체하는 방식이 좋습니다.

### 6.5 검증은 “원격 첫 번째 인증서” 기준입니다

`verify.TLS()`는 peer certificate의 첫 번째 leaf certificate fingerprint만 비교합니다.

서비스가 TLS termination, 프록시, SNI, 또는 다중 인증서 구성을 쓰면 `server_name`과 대상 포트 설정이 특히 중요합니다.

## 7. 추천 다음 작업 순서

우선순위 기준으로 추천하면:

1. 테스트 추가
2. SSH host key 검증 추가
3. 업로드를 원자적 교체 방식으로 개선
4. 배포 결과를 더 구조화해서 출력
5. 병렬 타깃 배포 옵션 추가
6. HTTP reload와 추가 검증 방식 확장

### 7.1 테스트는 이렇게 시작하면 좋습니다

가장 먼저 붙이기 쉬운 테스트:

- `internal/config`
  - 기본값 주입
  - 필수 필드 검증
  - reload 타입별 validation
- `internal/deploy`
  - `reloadCommand()` 생성 로직
- `internal/cert`
  - SAN 자동 보정
  - 잘못된 IP 입력 처리

지금 구조는 `deploy.Run()`이 concrete dependency에 직접 붙어 있어서 통합 테스트가 다소 어렵습니다. 다음 단계에서 인터페이스 분리를 하면 테스트가 훨씬 편해집니다.

## 8. 구조 개선 포인트

리팩토링 후보:

- `deploy.Runner`에 의존성 주입
  - cert generator
  - ssh client factory
  - verifier
- reload command builder 분리
- logger 인터페이스화
- 결과 구조체 확장
  - target별 상태
  - fingerprint
  - 소요 시간

특히 `Runner`가 지금은 orchestration과 출력까지 같이 잡고 있어서, 조금만 커져도 테스트와 확장이 불편해질 가능성이 큽니다.

## 9. 빠른 개발 메모

- 로컬 cert 파일 경로를 지정하지 않으면 `certs/<target>.crt`, `certs/<target>.key`로 생성됩니다.
- 인증서 SAN이 비어 있으면 `verify.host`를 바탕으로 DNS 또는 IP SAN을 자동 채웁니다.
- 다중 타깃은 순차 처리입니다.
- 현재 리포지토리에는 `.git` 디렉터리가 없어 `git status`는 사용할 수 없는 상태였습니다.

## 10. 제가 이어받는 개발자라면 첫 커밋은 이렇게 할 것 같습니다

가장 안전한 첫 작업:

1. `internal/config` 테스트 추가
2. `reloadCommand()` 테스트 추가
3. 업로드를 temp file + chmod + mv 방식으로 변경
4. SSH host key 검증 옵션을 config에 추가

이 순서가 좋은 이유는:

- 동작을 더 안전하게 만들고
- 회귀를 잡을 테스트 기반을 만들고
- 이후 기능 확장도 쉬워지기 때문입니다.
