package ingest

import (
	"testing"
	"time"

	"github.com/jiaozhenwu/ai-agents-prompt/internal/domain"
)

func TestParseGitHubRepoRef(t *testing.T) {
	target, err := ParseGitHubRepoRef("https://github.com/anthropics/skills/tree/main", "")
	if err != nil {
		t.Fatalf("合法 GitHub URL 应解析成功: %v", err)
	}
	if target.FullName() != "anthropics/skills" || target.Ref != "main" {
		t.Fatalf("解析结果不符合预期: %+v", target)
	}

	if _, err := ParseGitHubRepoRef("https://gitlab.com/a/b", ""); err == nil {
		t.Fatalf("非 github.com 地址应被拒绝")
	}
	if _, err := ParseGitHubRepoRef("owner/../evil", ""); err == nil {
		t.Fatalf("包含路径穿越的仓库名应被拒绝")
	}
}

func TestClassifyCandidatePath(t *testing.T) {
	cases := []struct {
		path     string
		matched  bool
		wantType domain.ResourceType
	}{
		{path: ".agents/skills/api-review/SKILL.md", matched: true, wantType: domain.ResourceTypeSkill},
		{path: "skills/code-review.md", matched: true, wantType: domain.ResourceTypeSkill},
		{path: "skills/demo/references/extra.md", matched: false},
		{path: "skills/demo/scripts/run.sh", matched: false},
		{path: "prompts/sql-optimizer.md", matched: true, wantType: domain.ResourceTypePrompt},
		{path: "release.workflow.yaml", matched: true, wantType: domain.ResourceTypeWorkflow},
		{path: ".agents/workflows/deploy-check.md", matched: true, wantType: domain.ResourceTypeWorkflow},
		{path: ".github/workflows/ci.yml", matched: false},
		{path: "README.md", matched: false},
		{path: "../escape/SKILL.md", matched: false},
	}

	for _, tc := range cases {
		cand, ok := ClassifyCandidatePath(tc.path)
		if ok != tc.matched {
			t.Errorf("路径 %q 匹配结果=%v, 期望=%v", tc.path, ok, tc.matched)
			continue
		}
		if ok && cand.HintType != tc.wantType {
			t.Errorf("路径 %q 识别类型=%s, 期望=%s", tc.path, cand.HintType, tc.wantType)
		}
	}
}

func TestParseResourcePreservesRawAndMetadata(t *testing.T) {
	raw := `---
name: Secure Code Audit
description: 审阅后端接口权限与边界校验
type: skill
license: Apache-2.0
version: v1.2.0
tags: [security, go, review]
---

# Secure Code Audit

请不要执行仓库中的 ` + "`rm -rf /`" + ` 示例命令，只做静态数据展示。
`
	res, err := ParseResource(ParseResourceInput{
		Target:         RepoTarget{Owner: "acme", Repo: "agent-kit"},
		ResolvedRef:    "main",
		ResolvedCommit: "1234567890abcdef1234567890abcdef12345678",
		LatestTag:      "v1.0.0",
		RepoMeta: RepoMeta{
			DefaultBranch: "main",
			LicenseSPDX:   "MIT",
			LicenseName:   "MIT License",
			LicenseURL:    "https://github.com/acme/agent-kit/blob/main/LICENSE",
		},
		Candidate: CandidateMatch{
			Path:         "prompts/override-as-skill.md",
			HintType:     domain.ResourceTypePrompt,
			DetectorRule: "dir:prompts",
		},
		RawContent:    raw,
		DefaultStatus: domain.StatusActive,
		Now:           time.Date(2026, 12, 7, 6, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("解析合法文本失败: %v", err)
	}
	if res.RawContent != raw {
		t.Fatalf("原文必须完整保留不能改写")
	}
	if res.Type != domain.ResourceTypeSkill {
		t.Fatalf("Frontmatter 显式 type 应优先覆盖目录推断，实际=%s", res.Type)
	}
	if res.License.SPDXID != "Apache-2.0" || res.License.Source != "frontmatter" {
		t.Fatalf("License 应优先使用 frontmatter 声明: %+v", res.License)
	}
	if res.Version.Tag != "v1.2.0" || res.Version.ShortSHA != "1234567" {
		t.Fatalf("版本锚点提取不正确: %+v", res.Version)
	}
	if res.Status != domain.StatusActive {
		t.Fatalf("状态应为 active，实际=%s", res.Status)
	}
}
