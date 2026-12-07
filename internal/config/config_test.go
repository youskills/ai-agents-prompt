package config

import "testing"

func TestLoadFromEnvDefaultsAndOverrides(t *testing.T) {
	t.Setenv("HUB_ADDR", "")
	t.Setenv("HUB_DATA_FILE", "")
	t.Setenv("GITHUB_API_BASE_URL", "")
	t.Setenv("GITHUB_RAW_BASE_URL", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("默认配置应校验通过，实际错误: %v", err)
	}
	if cfg.Addr != ":8080" || cfg.DataFile != "./data/hub.json" {
		t.Fatalf("默认值不符合预期: %+v", cfg)
	}
	if len(cfg.CORSAllowedOrigins) != 1 || cfg.CORSAllowedOrigins[0] != "http://localhost:3000" {
		t.Fatalf("默认 CORS 配置不符合预期: %+v", cfg.CORSAllowedOrigins)
	}
}

func TestConfigValidateErrors(t *testing.T) {
	invalidCases := []struct {
		name string
		cfg  Config
	}{
		{
			name: "空监听地址",
			cfg:  Config{Addr: " ", DataFile: "./data/hub.json", GitHubAPIBaseURL: "https://api.github.com", GitHubRawBaseURL: "https://raw.githubusercontent.com"},
		},
		{
			name: "空数据文件",
			cfg:  Config{Addr: ":8080", DataFile: "", GitHubAPIBaseURL: "https://api.github.com", GitHubRawBaseURL: "https://raw.githubusercontent.com"},
		},
		{
			name: "非法 GitHub API URL",
			cfg:  Config{Addr: ":8080", DataFile: "./data/hub.json", GitHubAPIBaseURL: "ftp://bad.example.com", GitHubRawBaseURL: "https://raw.githubusercontent.com"},
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.cfg.Validate(); err == nil {
				t.Fatalf("期望校验失败，但返回 nil")
			}
		})
	}
}
