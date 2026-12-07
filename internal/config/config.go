package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

// Config 定义服务启动所需的集中配置，禁止在业务模块中分散读取环境变量。
type Config struct {
	// Addr 服务监听地址，例如 ":8080" 或 "127.0.0.1:8080"。
	Addr string
	// DataFile 本地 JSON 持久化数据文件路径。
	DataFile string
	// GitHubAPIBaseURL GitHub REST API 基础地址。
	GitHubAPIBaseURL string
	// GitHubRawBaseURL GitHub Raw 原始文件基础地址。
	GitHubRawBaseURL string
	// GitHubToken 可选的 GitHub 访问令牌，用于提高只读采集配额。
	GitHubToken string
	// CORSAllowedOrigins 允许跨域访问的前端 Origin 列表，便于后续嵌入 sms-platform。
	CORSAllowedOrigins []string
}

// LoadFromEnv 从环境变量加载并校验服务配置，缺少必填项或格式非法时直接返回错误。
func LoadFromEnv() (*Config, error) {
	cfg := &Config{
		Addr:             getEnvOrDefault("HUB_ADDR", ":8080"),
		DataFile:         getEnvOrDefault("HUB_DATA_FILE", "./data/hub.json"),
		GitHubAPIBaseURL: strings.TrimRight(getEnvOrDefault("GITHUB_API_BASE_URL", "https://api.github.com"), "/"),
		GitHubRawBaseURL: strings.TrimRight(getEnvOrDefault("GITHUB_RAW_BASE_URL", "https://raw.githubusercontent.com"), "/"),
		GitHubToken:      strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
	}

	rawOrigins := getEnvOrDefault("CORS_ALLOWED_ORIGINS", "http://localhost:3000")
	for _, item := range strings.Split(rawOrigins, ",") {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" {
			cfg.CORSAllowedOrigins = append(cfg.CORSAllowedOrigins, trimmed)
		}
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Validate 校验配置字段完整性与 URL 合法性，防止以无效配置静默启动。
func (c *Config) Validate() error {
	if strings.TrimSpace(c.Addr) == "" {
		return fmt.Errorf("HUB_ADDR 不能为空")
	}
	if strings.TrimSpace(c.DataFile) == "" {
		return fmt.Errorf("HUB_DATA_FILE 不能为空")
	}
	if err := validateHTTPURL("GITHUB_API_BASE_URL", c.GitHubAPIBaseURL); err != nil {
		return err
	}
	if err := validateHTTPURL("GITHUB_RAW_BASE_URL", c.GitHubRawBaseURL); err != nil {
		return err
	}
	return nil
}

// validateHTTPURL 校验指定配置项是否为合法的 http/https URL。
func validateHTTPURL(key, raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed == nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("%s 必须是合法的 http 或 https 地址，当前值: %q", key, raw)
	}
	return nil
}

// getEnvOrDefault 读取环境变量并在为空白时回退默认值。
func getEnvOrDefault(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}
