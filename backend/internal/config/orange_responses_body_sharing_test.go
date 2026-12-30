package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// Orange 特有：验证缺省开启、YAML 和容器环境变量的优先级。
func TestOrangeResponsesBodySharing(t *testing.T) {
	for _, tc := range []struct {
		name, yaml, env string
		want            bool
	}{
		{"default on", "", "", true},
		{"YAML on", "true", "", true},
		{"YAML off", "false", "", false},
		{"boolean off without YAML", "", "false", false},
		{"numeric on without YAML", "", "1", true},
		{"numeric off overrides YAML", "true", "0", false},
		{"boolean on overrides YAML", "false", "true", true},
		{"boolean off overrides YAML", "true", "false", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetViperWithJWTSecret(t)
			if tc.yaml != "" {
				file := filepath.Join(t.TempDir(), "config.yaml")
				require.NoError(t, os.WriteFile(file, []byte("gateway:\n  responses_body_sharing: "+tc.yaml+"\n"), 0o600))
				t.Setenv("CONFIG_FILE", file)
			}
			t.Setenv("GATEWAY_RESPONSES_BODY_SHARING", tc.env)
			cfg, err := Load()
			require.NoError(t, err)
			require.Equal(t, tc.want, cfg.Gateway.ResponsesBodySharing)
		})
	}
}
