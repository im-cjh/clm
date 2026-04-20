# CLM (Certificate Lifecycle Management) 구현 명세

## 목적

KMS 기반 환경에서 TLS 인증서의 라이프사이클을 자동으로 관리한다.

- 인증서 발급
- 만료 감지
- 자동 재발급
- 배포 및 적용
- 상태 관리

## 아키텍처 개요

### 역할 분리

#### KMS (외부 컴포넌트)

- KEK 관리
- Private Key 보호 (wrap / unwrap)
- CA 초기화 (Root / Issuing)
- Certificate Signing 수행

#### CLM (본 구현 대상)

- 인증서 라이프사이클 오케스트레이션
- CSR 생성
- 인증서 발급 요청
- 배포 및 reload
- 상태 관리

### 구조

```text
CLM Layer
  ↓
Signer Interface
  ↓
KMS (CA + Key Management)
```

## 동작 흐름

### 1. 초기 상태

- KMS는 이미 초기화되어 있어야 한다.
- Root CA가 존재해야 한다.
- Issuing CA는 선택적으로 존재할 수 있다.
- CLM은 CA 생성 기능을 포함하지 않는다.

### 2. 인증서 발급 흐름

```text
CLM: Generate CSR
  ↓
Call Signer.sign()
  ↓
KMS: Sign CSR
  ↓
Certificate 반환
  ↓
CLM: Certificate 저장
  ↓
Service 배포
```

### 3. 자동 갱신 흐름

```text
Scheduler: cert 만료 체크

IF now >= expire - threshold:
    재발급 수행
```

### 4. 배포 흐름

```text
New Certificate 생성
  ↓
파일 교체 (atomic)
  ↓
서비스 reload
  ↓
검증
```

## 주요 컴포넌트

### 1. Certificate Manager

- 인증서 생성 및 갱신
- 상태 관리

### 2. Signer Interface

```cpp
class ICertificateSigner {
public:
    virtual Certificate sign(const CSR& csr) = 0;
};
```

#### 구현체

- `KMSSigner` (기본)
- `ExternalSigner` (future)

### 3. Scheduler

- 주기적 실행
- 만료 감지

### 4. Deployer

- 인증서 파일 교체
- 서비스 reload

### 5. Storage

- 인증서 저장
- 메타데이터 저장

## 데이터 모델

### Certificate Table

| 필드 | 설명 |
| --- | --- |
| `cert_id` | 인증서 ID |
| `subject` | 인증서 Subject |
| `issuer` | 발급자 |
| `serial_number` | 인증서 일련번호 |
| `not_before` | 유효 시작 시각 |
| `not_after` | 유효 종료 시각 |
| `status` | `ACTIVE` / `EXPIRED` / `REVOKED` |
| `path` | 인증서 저장 경로 |

### CA Reference

| 필드 | 설명 |
| --- | --- |
| `ca_type` | `root` / `issuing` |
| `signer_type` | signer 구현 타입 |

## 인증서 정책

### 유효기간

| 대상 | 기간 |
| --- | --- |
| TLS Server Cert | 1~2년 |

### 갱신 기준

- 만료 60일 전 자동 갱신

### 알고리즘

- RSA 2048 이상 또는 ECDSA
- SHA-256 이상

## 파일 구조

```text
/opt/owlkms/
  pki/
    certs/
    private/
    runtime/
      current_cert.pem
      current_key.pem
```

## 배포 전략

### 방식

- atomic file replace 또는 symlink 교체
- reload 기반 적용
- restart 금지

### 롤백

- 이전 인증서 백업 유지
- 실패 시 즉시 복구

## CLI 명령

```text
owl.clm issue
owl.clm rotate
owl.clm status
owl.clm list
```

## 제한사항

- CA 생성 기능 포함하지 않음
- Private key 직접 접근 금지
- CRL / OCSP 미구현

## 확장 고려사항

### External PKI 지원

- CSR export
- signed cert import

### Multi Service 지원

- 여러 서비스 인증서 관리

### Policy Engine

- SAN 제한
- 유효기간 제한

## 핵심 원칙

- CLM은 CA가 아니다.
- KMS만 private key를 다룬다.
- 인증서는 짧게 유지하고 자동 갱신한다.
- 구조는 확장 가능하게 설계한다.

## 최종 목표

KMS TLS 인증서를 자동으로 갱신하고, 향후 내부 PKI 기능으로 확장 가능한 CLM 시스템을 구축한다.
