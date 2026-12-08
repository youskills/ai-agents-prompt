package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// ResourceType 表示资源资产的分类枚举。
type ResourceType string

const (
	// ResourceTypeSkill 表示 Agent 可加载的技能说明（如 SKILL.md）。
	ResourceTypeSkill ResourceType = "skill"
	// ResourceTypePrompt 表示可复用的提示词模板或系统提示。
	ResourceTypePrompt ResourceType = "prompt"
	// ResourceTypeWorkflow 表示 Agent 工作流、规则或命令编排定义。
	ResourceTypeWorkflow ResourceType = "workflow"
)

// IsValid 判断资源类型是否为平台支持的合法值。
func (t ResourceType) IsValid() bool {
	switch t {
	case ResourceTypeSkill, ResourceTypePrompt, ResourceTypeWorkflow:
		return true
	default:
		return false
	}
}

// ResourceStatus 表示资源在资产库中的生命周期状态。
type ResourceStatus string

const (
	// StatusDraft 表示已解析入库但暂未公开推荐的草稿状态。
	StatusDraft ResourceStatus = "draft"
	// StatusActive 表示校验通过且可对外浏览、搜索和复制的生效状态。
	StatusActive ResourceStatus = "active"
	// StatusArchived 表示已归档下线但保留溯源快照的历史状态。
	StatusArchived ResourceStatus = "archived"
	// StatusInvalid 表示解析或基础字段校验失败的异常状态。
	StatusInvalid ResourceStatus = "invalid"
)

// IsValid 判断资源状态是否为合法枚举。
func (s ResourceStatus) IsValid() bool {
	switch s {
	case StatusDraft, StatusActive, StatusArchived, StatusInvalid:
		return true
	default:
		return false
	}
}

// CanTransitionTo 判断当前状态是否允许流转到目标状态，防止非法状态跳跃。
func (s ResourceStatus) CanTransitionTo(target ResourceStatus) bool {
	if !s.IsValid() || !target.IsValid() {
		return false
	}
	if s == target {
		return true
	}
	switch s {
	case StatusDraft:
		return target == StatusActive || target == StatusArchived || target == StatusInvalid
	case StatusActive:
		return target == StatusDraft || target == StatusArchived
	case StatusArchived:
		return target == StatusActive || target == StatusDraft
	case StatusInvalid:
		// 异常资源通常需重新采集修复，允许管理员人工置回草稿或归档。
		return target == StatusDraft || target == StatusArchived
	default:
		return false
	}
}

// ContentFormat 表示原文文本格式，仅用于界面高亮和元数据标记。
type ContentFormat string

const (
	FormatMarkdown ContentFormat = "markdown"
	FormatYAML     ContentFormat = "yaml"
	FormatJSON     ContentFormat = "json"
	FormatText     ContentFormat = "text"
)

// SourceInfo 记录资源的 GitHub 溯源信息，确保每条资产可追踪至具体仓库与提交。
type SourceInfo struct {
	Provider       string `json:"provider"`
	Repo           string `json:"repo"`
	RepoURL        string `json:"repo_url"`
	Ref            string `json:"ref"`
	ResolvedCommit string `json:"resolved_commit"`
	FilePath       string `json:"file_path"`
	BlobURL        string `json:"blob_url"`
	RawURL         string `json:"raw_url"`
}

// LicenseInfo 记录资源的开源许可证及其提取来源。
type LicenseInfo struct {
	SPDXID string `json:"spdx_id"`
	Name   string `json:"name"`
	URL    string `json:"url,omitempty"`
	// Source 取值为 "frontmatter"、"repository" 或 "unknown"。
	Source string `json:"source"`
}

// VersionInfo 记录采集时的版本锚点信息。
type VersionInfo struct {
	Tag       string `json:"tag,omitempty"`
	Ref       string `json:"ref"`
	CommitSHA string `json:"commit_sha"`
	ShortSHA  string `json:"short_sha"`
	UpdatedAt string `json:"updated_at"`
}

// ResourceMetadata 保存解析过程中提取的安全结构化元数据，不包含任何可执行代码。
type ResourceMetadata struct {
	DetectorRule string            `json:"detector_rule"`
	Frontmatter  map[string]string `json:"frontmatter,omitempty"`
	ByteSize     int               `json:"byte_size"`
	LineCount    int               `json:"line_count"`
	ParseError   string            `json:"parse_error,omitempty"`
}

// ResourceCase 表示基于同一 Skill/Prompt 在不同模型或变量下跑出的实测案例与预览。
type ResourceCase struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	Model          string `json:"model"`
	Summary        string `json:"summary,omitempty"`
	Variables      string `json:"variables,omitempty"`
	ThumbURL       string `json:"thumb_url,omitempty"`
	DesktopShotURL string `json:"desktop_shot_url,omitempty"`
	MobileShotURL  string `json:"mobile_shot_url,omitempty"`
	DemoURL        string `json:"demo_url,omitempty"`
}

// Resource 是 AI Skills & Prompts Hub 的核心领域实体。
type Resource struct {
	ID               string           `json:"id"`
	Slug             string           `json:"slug"`
	Type             ResourceType     `json:"type"`
	Status           ResourceStatus   `json:"status"`
	Verified         bool             `json:"verified,omitempty"`
	VerificationNote string           `json:"verification_note,omitempty"`
	CoverImage       string           `json:"cover_image,omitempty"`
	GalleryImages    []string         `json:"gallery_images,omitempty"`
	Cases            []ResourceCase   `json:"cases,omitempty"`
	Title            string           `json:"title"`
	Description      string           `json:"description"`
	Tags             []string         `json:"tags"`
	RawContent       string           `json:"raw_content"`
	ContentFormat    ContentFormat    `json:"content_format"`
	ContentSHA256    string           `json:"content_sha256"`
	Source           SourceInfo       `json:"source"`
	License          LicenseInfo      `json:"license"`
	Version          VersionInfo      `json:"version"`
	Metadata         ResourceMetadata `json:"metadata"`
	CreatedAt        string           `json:"created_at"`
	UpdatedAt        string           `json:"updated_at"`
}

// ResourceSummary 是用于列表页展示的精简视图，避免列表响应携带过大的完整原文。
type ResourceSummary struct {
	ID               string           `json:"id"`
	Slug             string           `json:"slug"`
	Type             ResourceType     `json:"type"`
	Status           ResourceStatus   `json:"status"`
	Verified         bool             `json:"verified,omitempty"`
	VerificationNote string           `json:"verification_note,omitempty"`
	CoverImage       string           `json:"cover_image,omitempty"`
	GalleryImages    []string         `json:"gallery_images,omitempty"`
	Cases            []ResourceCase   `json:"cases,omitempty"`
	Title            string           `json:"title"`
	Description      string           `json:"description"`
	Tags             []string         `json:"tags"`
	ContentFormat    ContentFormat    `json:"content_format"`
	ContentSHA256    string           `json:"content_sha256"`
	Source           SourceInfo       `json:"source"`
	License          LicenseInfo      `json:"license"`
	Version          VersionInfo      `json:"version"`
	Metadata         ResourceMetadata `json:"metadata"`
	CreatedAt        string           `json:"created_at"`
	UpdatedAt        string           `json:"updated_at"`
}

// ToSummary 将完整资源投影为列表摘要视图。
func (r Resource) ToSummary() ResourceSummary {
	tags := r.Tags
	if tags == nil {
		tags = []string{}
	}
	return ResourceSummary{
		ID:               r.ID,
		Slug:             r.Slug,
		Type:             r.Type,
		Status:           r.Status,
		Verified:         r.Verified,
		VerificationNote: r.VerificationNote,
		CoverImage:       r.CoverImage,
		GalleryImages:    r.GalleryImages,
		Cases:            r.Cases,
		Title:            r.Title,
		Description:      r.Description,
		Tags:             tags,
		ContentFormat:    r.ContentFormat,
		ContentSHA256:    r.ContentSHA256,
		Source:           r.Source,
		License:          r.License,
		Version:          r.Version,
		Metadata:         r.Metadata,
		CreatedAt:        r.CreatedAt,
		UpdatedAt:        r.UpdatedAt,
	}
}

// BuildResourceID 根据来源平台、规范化仓库名和文件路径生成确定性资源 ID，保证重复采集幂等更新。
func BuildResourceID(provider, repo, filePath string) string {
	key := strings.ToLower(strings.TrimSpace(provider)) + "|" +
		strings.ToLower(strings.TrimSpace(repo)) + "|" +
		strings.TrimSpace(filePath)
	sum := sha256.Sum256([]byte(key))
	return "res_" + hex.EncodeToString(sum[:])[:12]
}

// IngestStatus 表示单次仓库采集任务的状态。
type IngestStatus string

const (
	IngestPending       IngestStatus = "pending"
	IngestRunning       IngestStatus = "running"
	IngestSucceeded     IngestStatus = "succeeded"
	IngestPartialFailed IngestStatus = "partial_failed"
	IngestFailed        IngestStatus = "failed"
)

// IngestItemResult 记录采集任务中单个候选文件的处理结果，便于审计排错。
type IngestItemResult struct {
	FilePath     string       `json:"file_path"`
	Action       string       `json:"action"` // created | updated | unchanged | skipped | failed
	ResourceID   string       `json:"resource_id,omitempty"`
	ResourceType ResourceType `json:"resource_type,omitempty"`
	Reason       string       `json:"reason,omitempty"`
}

// IngestRun 记录一次 GitHub 仓库采集任务的完整上下文和统计信息。
type IngestRun struct {
	ID             string             `json:"id"`
	Provider       string             `json:"provider"`
	Repo           string             `json:"repo"`
	RequestedRef   string             `json:"requested_ref,omitempty"`
	ResolvedRef    string             `json:"resolved_ref,omitempty"`
	ResolvedCommit string             `json:"resolved_commit,omitempty"`
	Status         IngestStatus       `json:"status"`
	ScannedFiles   int                `json:"scanned_files"`
	MatchedFiles   int                `json:"matched_files"`
	CreatedCount   int                `json:"created_count"`
	UpdatedCount   int                `json:"updated_count"`
	UnchangedCount int                `json:"unchanged_count"`
	SkippedCount   int                `json:"skipped_count"`
	FailedCount    int                `json:"failed_count"`
	ErrorMessage   string             `json:"error_message,omitempty"`
	Items          []IngestItemResult `json:"items"`
	StartedAt      string             `json:"started_at"`
	FinishedAt     string             `json:"finished_at,omitempty"`
}

// NewIngestRun 创建一条初始化的采集任务记录。
func NewIngestRun(id, repo, requestedRef string, now time.Time) IngestRun {
	return IngestRun{
		ID:           id,
		Provider:     "github",
		Repo:         repo,
		RequestedRef: requestedRef,
		Status:       IngestRunning,
		Items:        []IngestItemResult{},
		StartedAt:    now.UTC().Format(time.RFC3339),
	}
}

// ListResourcesFilter 定义资源列表查询条件。
type ListResourcesFilter struct {
	Query    string
	Type     ResourceType
	Status   ResourceStatus
	Repo     string
	Tag      string
	Page     int
	PageSize int
}

// ResourceFacets 汇总当前条件下各类型数量，方便前端筛选 Tab 展示。
type ResourceFacets struct {
	Total    int `json:"total"`
	Skill    int `json:"skill"`
	Prompt   int `json:"prompt"`
	Workflow int `json:"workflow"`
}

// ListResourcesResult 封装分页后的资源列表和统计切面。
type ListResourcesResult struct {
	Items      []ResourceSummary `json:"items"`
	Total      int               `json:"total"`
	Page       int               `json:"page"`
	PageSize   int               `json:"page_size"`
	TotalPages int               `json:"total_pages"`
	Facets     ResourceFacets    `json:"facets"`
}

// ValidateResourceForSave 在写入存储前校验核心业务字段是否完整。
func ValidateResourceForSave(r Resource) error {
	if strings.TrimSpace(r.ID) == "" {
		return fmt.Errorf("资源 ID 不能为空")
	}
	if !r.Type.IsValid() {
		return fmt.Errorf("无效的资源类型: %q", r.Type)
	}
	if !r.Status.IsValid() {
		return fmt.Errorf("无效的资源状态: %q", r.Status)
	}
	if strings.TrimSpace(r.Title) == "" {
		return fmt.Errorf("资源标题不能为空")
	}
	if strings.TrimSpace(r.Source.Repo) == "" || strings.TrimSpace(r.Source.FilePath) == "" {
		return fmt.Errorf("资源来源仓库和文件路径不能为空")
	}
	if r.RawContent == "" {
		return fmt.Errorf("资源原文不能为空")
	}
	return nil
}
