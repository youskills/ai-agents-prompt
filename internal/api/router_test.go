package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiaozhenwu/ai-agents-prompt/internal/ingest"
	"github.com/jiaozhenwu/ai-agents-prompt/internal/store"
	"github.com/jiaozhenwu/ai-agents-prompt/web"
)

type fakeGitHubFixture struct {
	commitSHA string
	files     map[string]string
	rateLimit bool
}

func startFakeGitHubServer(fx *fakeGitHubFixture) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fx.rateLimit {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/repos/acme/ai-pack":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"default_branch": "main",
				"license": map[string]any{
					"spdx_id":  "MIT",
					"name":     "MIT License",
					"html_url": "https://github.com/acme/ai-pack/blob/main/LICENSE",
				},
			})
		case "/repos/acme/ai-pack/commits/main":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"sha": fx.commitSHA,
			})
		case "/repos/acme/ai-pack/tags":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"name": "v0.9.0"},
			})
		case "/repos/acme/ai-pack/git/trees/" + fx.commitSHA:
			tree := make([]map[string]any, 0, len(fx.files))
			for p, content := range fx.files {
				tree = append(tree, map[string]any{
					"path": p,
					"type": "blob",
					"size": len(content),
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"tree": tree})
		default:
			prefix := "/acme/ai-pack/" + fx.commitSHA + "/"
			if strings.HasPrefix(r.URL.Path, prefix) {
				rel := strings.TrimPrefix(r.URL.Path, prefix)
				content, ok := fx.files[rel]
				if !ok {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				_, _ = w.Write([]byte(content))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func TestEndToEndIngestListDetailRawAndStatus(t *testing.T) {
	fx := &fakeGitHubFixture{
		commitSHA: "abcdef1234567890abcdef1234567890abcdef12",
		files: map[string]string{
			".agents/skills/code-review/SKILL.md": "---\nname: Code Review Skill\ndescription: 检查边界与测试覆盖\ntags: [review, quality]\n---\n\n# Code Review Skill\n\n检查变更。",
			"prompts/release-notes.prompt.md":     "# Release Notes Prompt\n\n请根据提交记录生成中文更新日志。",
			".agents/workflows/pr-check.md":       "# PR Check Workflow\n\n1. 运行单元测试\n2. 核对接口文档",
			".github/workflows/ci.yml":            "name: CI\non: [push]",
			"scripts/evil.sh":                     "#!/bin/sh\necho should-never-run",
		},
	}
	ghServer := startFakeGitHubServer(fx)
	defer ghServer.Close()

	dataFile := filepath.Join(t.TempDir(), "hub.json")
	st, err := store.NewJSONStore(dataFile)
	if err != nil {
		t.Fatalf("初始化 store 失败: %v", err)
	}
	fetcher := ingest.NewHTTPClientGitHubFetcher(ghServer.URL, ghServer.URL, "")
	svc := ingest.NewService(fetcher, st)
	srv := NewServer(st, svc, []string{"http://localhost:3000"}, web.Assets, "test-m1")

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. 验证静态首页可访问。
	pageResp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("访问首页失败: %v", err)
	}
	pageResp.Body.Close()
	if pageResp.StatusCode != http.StatusOK {
		t.Fatalf("首页状态码期望 200，实际 %d", pageResp.StatusCode)
	}

	// 2. 触发 GitHub 仓库采集。
	ingestBody := bytes.NewBufferString(`{"repo":"acme/ai-pack"}`)
	resp, err := http.Post(ts.URL+"/api/v1/ingest/github", "application/json", ingestBody)
	if err != nil {
		t.Fatalf("调用采集接口失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("采集接口期望 200，实际 %d", resp.StatusCode)
	}

	var ingestEnv struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Run struct {
				ID           string `json:"id"`
				CreatedCount int    `json:"created_count"`
				MatchedFiles int    `json:"matched_files"`
				SkippedCount int    `json:"skipped_count"`
			} `json:"run"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&ingestEnv); err != nil {
		t.Fatalf("解码采集响应失败: %v", err)
	}
	if ingestEnv.Code != CodeSuccess || ingestEnv.Data.Run.CreatedCount != 3 || ingestEnv.Data.Run.SkippedCount != 2 {
		t.Fatalf("采集统计不符合预期: %+v", ingestEnv)
	}

	// 3. 查询列表与 Facets。
	listResp, err := http.Get(ts.URL + "/api/v1/resources?type=skill")
	if err != nil {
		t.Fatalf("查询资源列表失败: %v", err)
	}
	defer listResp.Body.Close()

	var listEnv struct {
		Code int `json:"code"`
		Data struct {
			Items []struct {
				ID      string `json:"id"`
				Title   string `json:"title"`
				License struct {
					SPDXID string `json:"spdx_id"`
				} `json:"license"`
				Version struct {
					Tag      string `json:"tag"`
					ShortSHA string `json:"short_sha"`
				} `json:"version"`
			} `json:"items"`
			Facets struct {
				Total    int `json:"total"`
				Skill    int `json:"skill"`
				Prompt   int `json:"prompt"`
				Workflow int `json:"workflow"`
			} `json:"facets"`
		} `json:"data"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&listEnv); err != nil {
		t.Fatalf("解码列表响应失败: %v", err)
	}
	if len(listEnv.Data.Items) != 1 || listEnv.Data.Facets.Total != 3 || listEnv.Data.Facets.Prompt != 1 || listEnv.Data.Facets.Workflow != 1 {
		t.Fatalf("列表与统计切面不符合预期: %+v", listEnv)
	}
	skillItem := listEnv.Data.Items[0]
	if skillItem.License.SPDXID != "MIT" || skillItem.Version.Tag != "v0.9.0" || skillItem.Version.ShortSHA != "abcdef1" {
		t.Fatalf("License 或版本回退元数据不正确: %+v", skillItem)
	}

	// 4. 查询详情与纯文本 Raw 接口。
	detailResp, err := http.Get(ts.URL + "/api/v1/resources/" + skillItem.ID)
	if err != nil {
		t.Fatalf("获取详情失败: %v", err)
	}
	defer detailResp.Body.Close()
	var detailEnv struct {
		Code int `json:"code"`
		Data struct {
			RawContent string `json:"raw_content"`
		} `json:"data"`
	}
	if err := json.NewDecoder(detailResp.Body).Decode(&detailEnv); err != nil {
		t.Fatalf("解码详情失败: %v", err)
	}
	if detailEnv.Data.RawContent != fx.files[".agents/skills/code-review/SKILL.md"] {
		t.Fatalf("详情原文与源文件不一致")
	}

	rawResp, err := http.Get(ts.URL + "/api/v1/resources/" + skillItem.ID + "/raw")
	if err != nil {
		t.Fatalf("获取 Raw 原文失败: %v", err)
	}
	rawResp.Body.Close()
	if ct := rawResp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("Raw 接口 Content-Type 应为 text/plain，实际=%s", ct)
	}

	// 5. 状态流转验证（active -> archived）。
	patchReq, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/v1/resources/"+skillItem.ID+"/status", bytes.NewBufferString(`{"status":"archived"}`))
	patchReq.Header.Set("Content-Type", "application/json")
	patchResp, err := http.DefaultClient.Do(patchReq)
	if err != nil {
		t.Fatalf("更新状态请求失败: %v", err)
	}
	patchResp.Body.Close()
	if patchResp.StatusCode != http.StatusOK {
		t.Fatalf("状态流转期望 200，实际 %d", patchResp.StatusCode)
	}

	// 6. 上游限流错误分类与不泄露内部地址检查。
	fx.rateLimit = true
	rlResp, err := http.Post(ts.URL+"/api/v1/ingest/github", "application/json", bytes.NewBufferString(`{"repo":"acme/ai-pack"}`))
	if err != nil {
		t.Fatalf("触发限流测试请求失败: %v", err)
	}
	defer rlResp.Body.Close()
	if rlResp.StatusCode != http.StatusBadGateway {
		t.Fatalf("上游限流期望 502，实际 %d", rlResp.StatusCode)
	}
	var errEnv Envelope
	if err := json.NewDecoder(rlResp.Body).Decode(&errEnv); err != nil {
		t.Fatalf("解码错误响应失败: %v", err)
	}
	if errEnv.Code != CodeUpstreamError || strings.Contains(errEnv.Message, "127.0.0.1") {
		t.Fatalf("错误码或公开消息不符合安全规范: %+v", errEnv)
	}
}
