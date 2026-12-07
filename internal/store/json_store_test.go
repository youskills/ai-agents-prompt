package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/jiaozhenwu/ai-agents-prompt/internal/domain"
)

func sampleResource(id, title, sha string, status domain.ResourceStatus) domain.Resource {
	now := "2026-12-07T06:00:00Z"
	return domain.Resource{
		ID:            id,
		Slug:          "sample",
		Type:          domain.ResourceTypeSkill,
		Status:        status,
		Title:         title,
		Description:   "用于验证本地持久化存储",
		Tags:          []string{"test"},
		RawContent:    "# " + title + "\n\n内容",
		ContentFormat: domain.FormatMarkdown,
		ContentSHA256: sha,
		Source: domain.SourceInfo{
			Provider:       "github",
			Repo:           "acme/demo",
			RepoURL:        "https://github.com/acme/demo",
			Ref:            "main",
			ResolvedCommit: "11111112222222",
			FilePath:       "SKILL.md",
			BlobURL:        "https://github.com/acme/demo/blob/11111112222222/SKILL.md",
			RawURL:         "https://raw.githubusercontent.com/acme/demo/11111112222222/SKILL.md",
		},
		License:   domain.LicenseInfo{SPDXID: "MIT", Name: "MIT License", Source: "repository"},
		Version:   domain.VersionInfo{Ref: "main", CommitSHA: "11111112222222", ShortSHA: "1111111", UpdatedAt: now},
		Metadata:  domain.ResourceMetadata{DetectorRule: "filename:skill.md", ByteSize: 16, LineCount: 3},
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func TestJSONStorePersistenceAndIdempotency(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hub.json")
	st, err := NewJSONStore(path)
	if err != nil {
		t.Fatalf("初始化 store 失败: %v", err)
	}

	res := sampleResource("res_001", "Skill One", "sha_v1", domain.StatusActive)
	action, _, err := st.UpsertResource(res)
	if err != nil || action != "created" {
		t.Fatalf("首次写入期望 created，实际 action=%s err=%v", action, err)
	}

	// 重复写入相同内容应幂等返回 unchanged。
	action, _, err = st.UpsertResource(res)
	if err != nil || action != "unchanged" {
		t.Fatalf("重复写入期望 unchanged，实际 action=%s err=%v", action, err)
	}

	// 人工归档后，再次采集同路径应保持 archived 状态不被重置。
	archived, err := st.UpdateResourceStatus("res_001", domain.StatusArchived, time.Now())
	if err != nil || archived.Status != domain.StatusArchived {
		t.Fatalf("归档更新失败: %+v err=%v", archived, err)
	}

	res.ContentSHA256 = "sha_v2"
	res.RawContent = "# Skill One v2"
	action, updated, err := st.UpsertResource(res)
	if err != nil || action != "updated" || updated.Status != domain.StatusArchived {
		t.Fatalf("更新后应保留归档状态，实际 action=%s status=%s err=%v", action, updated.Status, err)
	}

	// 重新从磁盘加载应读回完整数据。
	reloaded, err := NewJSONStore(path)
	if err != nil {
		t.Fatalf("重新加载 store 失败: %v", err)
	}
	got, err := reloaded.GetResourceByID("res_001")
	if err != nil || got.ContentSHA256 != "sha_v2" {
		t.Fatalf("重载后数据不一致: %+v err=%v", got, err)
	}

	// 非法状态流转应返回 ErrInvalidTransition。
	_, err = reloaded.UpdateResourceStatus("res_001", domain.StatusInvalid, time.Now())
	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("期望 ErrInvalidTransition，实际 err=%v", err)
	}
}
