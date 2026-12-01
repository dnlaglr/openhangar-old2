package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name        string
		base, local string
		want        Config
		wantErr     string
	}{
		{name: "no files"},
		{
			name: "base only",
			base: `{"setup": ["pnpm install"], "run": ["pnpm dev"], "teardown": ["docker compose down"], "cwd": "web"}`,
			want: Config{Setup: []string{"pnpm install"}, Run: []string{"pnpm dev"}, Teardown: []string{"docker compose down"}, Cwd: "web"},
		},
		{
			name:  "local array replaces",
			base:  `{"setup": ["pnpm install"], "run": ["pnpm dev"]}`,
			local: `{"run": ["pnpm dev --host"]}`,
			want:  Config{Setup: []string{"pnpm install"}, Run: []string{"pnpm dev --host"}},
		},
		{
			name:  "local before and after extend",
			base:  `{"setup": ["pnpm install"]}`,
			local: `{"setup": {"before": ["cp ../.env ."], "after": ["pnpm db:seed"]}}`,
			want:  Config{Setup: []string{"cp ../.env .", "pnpm install", "pnpm db:seed"}},
		},
		{
			name:  "local empty array clears",
			base:  `{"teardown": ["docker compose down"]}`,
			local: `{"teardown": []}`,
			want:  Config{Teardown: []string{}},
		},
		{
			name:  "local only",
			local: `{"run": {"after": ["pnpm storybook"]}, "cwd": "app"}`,
			want:  Config{Run: []string{"pnpm storybook"}, Cwd: "app"},
		},
		{
			name:  "presets merge by name",
			base:  `{"presets": {"aider": "aider", "codex": "codex"}}`,
			local: `{"presets": {"aider": "aider --model sonnet"}}`,
			want:  Config{Presets: map[string]string{"aider": "aider --model sonnet", "codex": "codex"}},
		},
		{name: "invalid json", base: `{"setup": [`, wantErr: File},
		{name: "unknown extension key", local: `{"run": {"before": [], "instead": []}}`, wantErr: "before"},
		{name: "cwd outside worktree", base: `{"cwd": "../other"}`, wantErr: "inside the worktree"},
		{name: "absolute cwd", local: `{"cwd": "/etc"}`, wantErr: "inside the worktree"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse([]byte(tt.base), []byte(tt.local))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want one mentioning %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
