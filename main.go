package main

import (
	"context" //timeout, 취소 같은 제어
	"fmt"
	"os"

	"clm/internal/cli"
)

// main() -> cli.Run() -> deploy.NewRunner() -> runner.Run() -> runner.runTarget()
// go run . deploy --config config.example.yaml
// os.Args[1:] -> ["deploy", "--config", "config.example.yaml"]
func main() {
	if err := cli.Run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
