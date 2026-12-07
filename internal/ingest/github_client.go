package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	// defaultHTTPTimeout 限制单次对 GitHub 上游请求的最大等待时间。
	defaultHTTPTimeout = 15 * time.Second
	// maxRawFileBytes 限制单文件最大采集体积（512 KiB），防止大文件占用过多内存。
	maxRawFileBytes = 512 * 1024
	// maxCandidateFiles 限制单次仓库采集最多拉取解析的候选文件数。
	maxCandidateFiles = 200
)

var (
	// ErrInvalidRepoInput 表示传入的仓库格式不合法。
	ErrInvalidRepoInput = errors.New("仓库格式无效")
	// ErrRepoNotFound 表示目标 GitHub 仓库或引用不存在。
	ErrRepoNotFound = errors.New("GitHub 仓库或分支不存在")
	// ErrRateLimited 表示触发了 GitHub API 访问频率限制。
	ErrRateLimited = errors.New("GitHub API 请求频率受限")
	// ErrUpstreamFailure 表示访问 GitHub 上游时发生网络或服务端异常。
	ErrUpstreamFailure = errors.New("访问 GitHub 上游失败")

	validRepoSegmentPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

// RepoTarget 表示解析标准化后的 GitHub 采集目标。
type RepoTarget struct {
	Owner string
	Repo  string
	Ref   string
}

// FullName 返回标准的 "owner/repo" 形式。
func (t RepoTarget) FullName() string {
	return t.Owner + "/" + t.Repo
}

// RepoURL 返回 GitHub 仓库主页地址。
func (t RepoTarget) RepoURL() string {
	return "https://github.com/" + t.FullName()
}

// ParseGitHubRepoRef 支持解析 "owner/repo" 或 GitHub URL，并校验不含非法路径字符。
func ParseGitHubRepoRef(rawRepo, explicitRef string) (RepoTarget, error) {
	trimmed := strings.TrimSpace(rawRepo)
	if trimmed == "" {
		return RepoTarget{}, fmt.Errorf("%w: 请提供 owner/repo 或 GitHub 仓库地址", ErrInvalidRepoInput)
	}

	var owner, repo, inferredRef string
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		u, err := url.Parse(trimmed)
		if err != nil || !strings.EqualFold(u.Host, "github.com") {
			return RepoTarget{}, fmt.Errorf("%w: 仅支持 github.com 仓库地址", ErrInvalidRepoInput)
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) < 2 {
			return RepoTarget{}, fmt.Errorf("%w: GitHub URL 缺少 owner 或 repo", ErrInvalidRepoInput)
		}
		owner = parts[0]
		repo = strings.TrimSuffix(parts[1], ".git")
		if len(parts) >= 4 && parts[2] == "tree" {
			inferredRef = strings.Join(parts[3:], "/")
		}
	} else {
		trimmed = strings.TrimSuffix(strings.Trim(trimmed, "/"), ".git")
		parts := strings.Split(trimmed, "/")
		if len(parts) != 2 {
			return RepoTarget{}, fmt.Errorf("%w: 请使用 owner/repo 格式", ErrInvalidRepoInput)
		}
		owner = parts[0]
		repo = parts[1]
	}

	if !isValidRepoSegment(owner) || !isValidRepoSegment(repo) {
		return RepoTarget{}, fmt.Errorf("%w: 仓库名包含非法字符", ErrInvalidRepoInput)
	}

	ref := strings.TrimSpace(explicitRef)
	if ref == "" {
		ref = strings.TrimSpace(inferredRef)
	}
	if strings.Contains(ref, "..") || strings.ContainsAny(ref, " \t\r\n\\") {
		return RepoTarget{}, fmt.Errorf("%w: 分支或引用名称不合法", ErrInvalidRepoInput)
	}

	return RepoTarget{
		Owner: owner,
		Repo:  repo,
		Ref:   ref,
	}, nil
}

func isValidRepoSegment(seg string) bool {
	if seg == "" || seg == "." || seg == ".." || strings.Contains(seg, "..") {
		return false
	}
	return validRepoSegmentPattern.MatchString(seg)
}

// RepoMeta 保存从 GitHub 获取的仓库默认分支和许可证信息。
type RepoMeta struct {
	DefaultBranch string
	LicenseSPDX   string
	LicenseName   string
	LicenseURL    string
}

// TreeEntry 表示仓库文件树中的单个文件节点。
type TreeEntry struct {
	Path string
	Size int64
}

// GitHubFetcher 抽象 GitHub 只读访问接口，便于生产采集与单元测试隔离。
type GitHubFetcher interface {
	FetchRepoMeta(ctx context.Context, target RepoTarget) (RepoMeta, error)
	ResolveCommit(ctx context.Context, target RepoTarget, ref string) (string, error)
	FetchLatestTag(ctx context.Context, target RepoTarget) (string, error)
	FetchTree(ctx context.Context, target RepoTarget, commitSHA string) ([]TreeEntry, error)
	FetchRawFile(ctx context.Context, target RepoTarget, commitSHA, filePath string) (string, error)
}

// HTTPClientGitHubFetcher 使用标准库 net/http 只读访问 GitHub REST API 与 Raw 内容接口。
type HTTPClientGitHubFetcher struct {
	apiBaseURL string
	rawBaseURL string
	token      string
	httpClient *http.Client
}

// NewHTTPClientGitHubFetcher 创建只读 GitHub 采集客户端。
func NewHTTPClientGitHubFetcher(apiBaseURL, rawBaseURL, token string) *HTTPClientGitHubFetcher {
	return &HTTPClientGitHubFetcher{
		apiBaseURL: strings.TrimRight(apiBaseURL, "/"),
		rawBaseURL: strings.TrimRight(rawBaseURL, "/"),
		token:      strings.TrimSpace(token),
		httpClient: &http.Client{Timeout: defaultHTTPTimeout},
	}
}

func (f *HTTPClientGitHubFetcher) FetchRepoMeta(ctx context.Context, target RepoTarget) (RepoMeta, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/%s", f.apiBaseURL, url.PathEscape(target.Owner), url.PathEscape(target.Repo))
	var payload struct {
		DefaultBranch string `json:"default_branch"`
		License       *struct {
			SPDXID  string `json:"spdx_id"`
			Name    string `json:"name"`
			HTMLURL string `json:"html_url"`
			URL     string `json:"url"`
		} `json:"license"`
	}
	if err := f.doJSON(ctx, endpoint, &payload); err != nil {
		return RepoMeta{}, err
	}

	meta := RepoMeta{
		DefaultBranch: payload.DefaultBranch,
	}
	if payload.License != nil {
		meta.LicenseSPDX = strings.TrimSpace(payload.License.SPDXID)
		meta.LicenseName = strings.TrimSpace(payload.License.Name)
		if payload.License.HTMLURL != "" {
			meta.LicenseURL = payload.License.HTMLURL
		} else {
			meta.LicenseURL = payload.License.URL
		}
	}
	if meta.DefaultBranch == "" {
		meta.DefaultBranch = "main"
	}
	return meta, nil
}

func (f *HTTPClientGitHubFetcher) ResolveCommit(ctx context.Context, target RepoTarget, ref string) (string, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/commits/%s",
		f.apiBaseURL,
		url.PathEscape(target.Owner),
		url.PathEscape(target.Repo),
		url.PathEscape(ref),
	)
	var payload struct {
		SHA string `json:"sha"`
	}
	if err := f.doJSON(ctx, endpoint, &payload); err != nil {
		return "", err
	}
	if strings.TrimSpace(payload.SHA) == "" {
		return "", fmt.Errorf("%w: 未返回 commit SHA", ErrUpstreamFailure)
	}
	return strings.TrimSpace(payload.SHA), nil
}

func (f *HTTPClientGitHubFetcher) FetchLatestTag(ctx context.Context, target RepoTarget) (string, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/tags?per_page=1",
		f.apiBaseURL,
		url.PathEscape(target.Owner),
		url.PathEscape(target.Repo),
	)
	var payload []struct {
		Name string `json:"name"`
	}
	if err := f.doJSON(ctx, endpoint, &payload); err != nil {
		return "", err
	}
	if len(payload) == 0 {
		return "", nil
	}
	return strings.TrimSpace(payload[0].Name), nil
}

func (f *HTTPClientGitHubFetcher) FetchTree(ctx context.Context, target RepoTarget, commitSHA string) ([]TreeEntry, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/git/trees/%s?recursive=1",
		f.apiBaseURL,
		url.PathEscape(target.Owner),
		url.PathEscape(target.Repo),
		url.PathEscape(commitSHA),
	)
	var payload struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
			Size int64  `json:"size"`
		} `json:"tree"`
	}
	if err := f.doJSON(ctx, endpoint, &payload); err != nil {
		return nil, err
	}

	entries := make([]TreeEntry, 0, len(payload.Tree))
	for _, node := range payload.Tree {
		if node.Type != "blob" {
			continue
		}
		if !isSafeRepoPath(node.Path) {
			continue
		}
		entries = append(entries, TreeEntry{
			Path: node.Path,
			Size: node.Size,
		})
	}
	return entries, nil
}

func (f *HTTPClientGitHubFetcher) FetchRawFile(ctx context.Context, target RepoTarget, commitSHA, filePath string) (string, error) {
	if !isSafeRepoPath(filePath) {
		return "", fmt.Errorf("%w: 非法文件路径 %q", ErrInvalidRepoInput, filePath)
	}
	escapedPath := escapeRepoPath(filePath)
	endpoint := fmt.Sprintf("%s/%s/%s/%s/%s",
		f.rawBaseURL,
		url.PathEscape(target.Owner),
		url.PathEscape(target.Repo),
		url.PathEscape(commitSHA),
		escapedPath,
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("%w: 构造文件请求失败: %v", ErrUpstreamFailure, err)
	}
	req.Header.Set("User-Agent", "ai-agents-prompt-hub/1.0")
	if f.token != "" {
		req.Header.Set("Authorization", "Bearer "+f.token)
	}

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUpstreamFailure, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", fmt.Errorf("%w: 文件 %s 不存在", ErrRepoNotFound, filePath)
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return "", fmt.Errorf("%w: HTTP %d", ErrRateLimited, resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("%w: HTTP %d", ErrUpstreamFailure, resp.StatusCode)
	}

	limited := io.LimitReader(resp.Body, maxRawFileBytes+1)
	rawBytes, err := io.ReadAll(limited)
	if err != nil {
		return "", fmt.Errorf("%w: 读取文件内容失败: %v", ErrUpstreamFailure, err)
	}
	if len(rawBytes) > maxRawFileBytes {
		return "", fmt.Errorf("文件体积超过 %d 字节上限，已跳过", maxRawFileBytes)
	}
	return string(rawBytes), nil
}

func (f *HTTPClientGitHubFetcher) doJSON(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("%w: 构造请求失败: %v", ErrUpstreamFailure, err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ai-agents-prompt-hub/1.0")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if f.token != "" {
		req.Header.Set("Authorization", "Bearer "+f.token)
	}

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUpstreamFailure, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ErrRepoNotFound
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		if resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.StatusCode == http.StatusTooManyRequests {
			return ErrRateLimited
		}
		return fmt.Errorf("%w: HTTP %d", ErrRateLimited, resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: HTTP %d", ErrUpstreamFailure, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if err != nil {
		return fmt.Errorf("%w: 读取响应失败: %v", ErrUpstreamFailure, err)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("%w: 解析 JSON 失败: %v", ErrUpstreamFailure, err)
	}
	return nil
}

// isSafeRepoPath 校验仓库相对路径，拦截路径穿越及异常控制字符。
func isSafeRepoPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") || strings.ContainsRune(p, 0) {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func escapeRepoPath(p string) string {
	parts := strings.Split(p, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}
