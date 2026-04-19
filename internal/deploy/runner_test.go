package deploy

import (
	"clm/internal/config"
	"testing"
)

// type ReloadConfig struct {
// 	Type        string `yaml:"type"`
// 	Signal      string `yaml:"signal"`
// 	ProcessName string `yaml:"process_name"`
// 	Command     string `yaml:"command"`
// 	Service     string `yaml:"service"`
// }

// reload 설정에 따라 명령 문자열이 잘 만들어지는지 테스트
func TestReadloadCommand(t *testing.T) {
	Target := []struct {
		Name   string
		Config config.Target
		want   string
	}{
		{
			Name: "signal reload",
			Config: config.Target{
				Reload: config.ReloadConfig{
					Type:        "signal",
					Signal:      "HUP",
					ProcessName: "myapp",
				},
			},
			want: "kill -HUP $(pidof myapp)",
		},
		{
			Name: "command reload",
			Config: config.Target{
				Reload: config.ReloadConfig{
					Type:    "command",
					Command: "systemctl reload myapp",
				},
			},
			want: "systemctl reload myapp",
		},
	}
	// Target := config.Target{
	// 	Reload: config.ReloadConfig{
	// 		Type:        "signal",
	// 		Signal:      "HUP",
	// 		ProcessName: "myapp",
	// 	},
	// }

	//서브 테스트
	for _, tc := range Target {
		t.Run(tc.Name, func(t *testing.T) {
			got := reloadCommand(tc.Config)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}

}
