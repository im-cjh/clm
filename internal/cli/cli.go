package cli

//직접 배포하지 않고, 명령어를 파싱하여 deploy 패키지로 전달하는 역할
import (
	"context"
	"errors"
	"flag" //CLI 플래그 파서
	"fmt"
	"io"

	"clm/internal/deploy"
)

// ctx는 타임아웃, 취소 같은 제어를 위해 사용
// args는 명령어와 플래그를 포함하는 문자열 슬라이스, 예: ["deploy", "--config", "config.yaml"]
func Run(ctx context.Context, args []string) error {

	//유효성 검증
	if len(args) == 0 {
		return usageError("missing command")
	}

	switch args[0] {
	case "deploy":
		return runDeploy(ctx, args[1:])
	case "version":
		return runVersion(ctx, args[1:])
	default:
		return usageError(fmt.Sprintf("unknown command: %s", args[0]))
	}
}

// 사용자가 deploy를 입력했을 때 실행되는 함수
func runDeploy(ctx context.Context, args []string) error {
	//FlagSet은 특정 명령에 대한 옵션 파서
	//"deploy"라는 이름의 FlagSet을 만들고, 오류가 발생해도 프로그램이 종료되지 않도록 설정
	// flag.ContinueOnError는 파싱 실패 시 프로그램을 바로 죽이지 말고 에러로 돌려달라는 의미
	fs := flag.NewFlagSet("deploy", flag.ContinueOnError)

	//Flag 패키지가 기본적으로 에러 메시지를 표준 에러로 출력하는데
	//그걸 전부 버리고, 출력 포맷을 직접 제어
	fs.SetOutput(io.Discard)

	//-config 옵션 정의
	//기본값: 빈 문자열
	//설명: "Path to YAML configuration"
	//fs가 “참조로 등록해둔 변수”를 가리킨다
	configPath := fs.String("config", "", "Path to YAML configuration")
	if err := fs.Parse(args); err != nil {
		return usageError(err.Error())
	}
	if *configPath == "" {
		return usageError("missing --config")
	}

	//옵션(-config 같은 거) 말고 남은 일반 인자가 있으면 에러
	//clm deploy something-extra --config config.yaml 이런거
	if fs.NArg() != 0 {
		return usageError("deploy does not accept positional arguments")
	}

	//설정 파일 경로를 넘겨서 Runner 객체를 생성
	runner, err := deploy.NewRunner(*configPath)
	if err != nil {
		return err
	}

	//실제 배포 수행
	//몇 개 실패했는지 구분하기 위해 summary 반환
	summary, err := runner.Run(ctx)
	if err != nil {
		return err
	}
	if summary.Failed > 0 {
		return errors.New("one or more targets failed")
	}
	return nil
}

func runVersion(ctx context.Context, args []string) error {
	fmt.Println("CLM Version: v0.1.0")
	return nil
}

func usageError(msg string) error {
	return fmt.Errorf("%s\nusage: clm deploy --config config.yaml", msg)
}
