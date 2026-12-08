package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jiaozhenwu/ai-agents-prompt/internal/domain"
)

var (
	// ErrNotFound 表示查询的资源或采集记录不存在。
	ErrNotFound = errors.New("目标记录不存在")
	// ErrInvalidTransition 表示请求的状态流转不符合生命周期约束。
	ErrInvalidTransition = errors.New("不允许的状态流转")
)

// persistedState 定义本地 JSON 文件的完整数据结构。
type persistedState struct {
	SchemaVersion int                        `json:"schema_version"`
	Resources     map[string]domain.Resource `json:"resources"`
	IngestRuns    []domain.IngestRun         `json:"ingest_runs"`
}

// JSONStore 提供线程安全且原子落盘的本地资源与采集历史存储。
type JSONStore struct {
	mu       sync.RWMutex
	filePath string
	state    persistedState
}

// NewJSONStore 初始化本地 JSON 存储；若文件存在则加载，否则创建空的初始状态。
func NewJSONStore(filePath string) (*JSONStore, error) {
	s := &JSONStore{
		filePath: filePath,
		state: persistedState{
			SchemaVersion: 1,
			Resources:     make(map[string]domain.Resource),
			IngestRuns:    []domain.IngestRun{},
		},
	}

	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, fmt.Errorf("读取存储文件失败: %w", err)
	}

	if len(strings.TrimSpace(string(raw))) == 0 {
		return s, nil
	}

	var loaded persistedState
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return nil, fmt.Errorf("解析存储文件 JSON 失败: %w", err)
	}
	if loaded.Resources == nil {
		loaded.Resources = make(map[string]domain.Resource)
	}
	if loaded.IngestRuns == nil {
		loaded.IngestRuns = []domain.IngestRun{}
	}
	s.state = loaded
	return s, nil
}

// UpsertResource 幂等新增或更新资源；当内容和关键元数据未变化时返回 "unchanged"。
func (s *JSONStore) UpsertResource(res domain.Resource) (string, domain.Resource, error) {
	if err := domain.ValidateResourceForSave(res); err != nil {
		return "", domain.Resource{}, fmt.Errorf("校验待保存资源失败: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	existing, exists := s.state.Resources[res.ID]
	if !exists {
		s.state.Resources[res.ID] = res
		if err := s.saveLocked(); err != nil {
			delete(s.state.Resources, res.ID)
			return "", domain.Resource{}, err
		}
		return "created", res, nil
	}

	// 保留首次创建时间；若人工已归档或已验证策展，重复采集不覆盖人工策展元数据。
	res.CreatedAt = existing.CreatedAt
	if existing.Status == domain.StatusArchived {
		res.Status = domain.StatusArchived
	}
	if existing.Verified {
		res.Verified = existing.Verified
		res.VerificationNote = existing.VerificationNote
		res.CoverImage = existing.CoverImage
		res.GalleryImages = existing.GalleryImages
		res.Cases = existing.Cases
		if strings.TrimSpace(existing.Title) != "" {
			res.Title = existing.Title
		}
		if strings.TrimSpace(existing.Description) != "" {
			res.Description = existing.Description
		}
	} else {
		if res.CoverImage == "" {
			res.CoverImage = existing.CoverImage
		}
		if len(res.GalleryImages) == 0 {
			res.GalleryImages = existing.GalleryImages
		}
		if len(res.Cases) == 0 {
			res.Cases = existing.Cases
		}
	}

	if existing.ContentSHA256 == res.ContentSHA256 &&
		existing.Source.ResolvedCommit == res.Source.ResolvedCommit &&
		existing.License.SPDXID == res.License.SPDXID &&
		existing.Type == res.Type &&
		existing.Status == res.Status {
		return "unchanged", existing, nil
	}

	s.state.Resources[res.ID] = res
	if err := s.saveLocked(); err != nil {
		s.state.Resources[res.ID] = existing
		return "", domain.Resource{}, err
	}
	return "updated", res, nil
}

// GetResourceByID 按 ID 获取完整资源详情（含原文）。
func (s *JSONStore) GetResourceByID(id string) (domain.Resource, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	res, ok := s.state.Resources[id]
	if !ok {
		return domain.Resource{}, ErrNotFound
	}
	return res, nil
}

// UpdateResourceStatus 按生命周期状态机校验并更新资源状态。
func (s *JSONStore) UpdateResourceStatus(id string, target domain.ResourceStatus, now time.Time) (domain.Resource, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	res, ok := s.state.Resources[id]
	if !ok {
		return domain.Resource{}, ErrNotFound
	}
	if !res.Status.CanTransitionTo(target) {
		return domain.Resource{}, fmt.Errorf("%w: 不能从 %s 流转为 %s", ErrInvalidTransition, res.Status, target)
	}
	if res.Status == target {
		return res, nil
	}

	prev := res
	res.Status = target
	res.UpdatedAt = now.UTC().Format(time.RFC3339)
	s.state.Resources[id] = res
	if err := s.saveLocked(); err != nil {
		s.state.Resources[id] = prev
		return domain.Resource{}, err
	}
	return res, nil
}

// ResourceCurationPatch 定义人工验证与中文策展更新字段。
type ResourceCurationPatch struct {
	Title            *string
	Description      *string
	Tags             *[]string
	Type             *domain.ResourceType
	Status           *domain.ResourceStatus
	Verified         *bool
	VerificationNote *string
	CoverImage       *string
	GalleryImages    *[]string
	Cases            *[]domain.ResourceCase
}

// UpdateResourceCuration 更新资源的中文标题/介绍、验证状态及封面/详情效果图。
func (s *JSONStore) UpdateResourceCuration(id string, patch ResourceCurationPatch, now time.Time) (domain.Resource, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	res, ok := s.state.Resources[id]
	if !ok {
		return domain.Resource{}, ErrNotFound
	}
	prev := res

	if patch.Title != nil {
		if t := strings.TrimSpace(*patch.Title); t != "" {
			res.Title = t
		}
	}
	if patch.Description != nil {
		res.Description = strings.TrimSpace(*patch.Description)
	}
	if patch.Tags != nil {
		res.Tags = append([]string(nil), (*patch.Tags)...)
	}
	if patch.Type != nil && patch.Type.IsValid() {
		res.Type = *patch.Type
	}
	if patch.Status != nil && patch.Status.IsValid() {
		res.Status = *patch.Status
	}
	if patch.Verified != nil {
		res.Verified = *patch.Verified
	}
	if patch.VerificationNote != nil {
		res.VerificationNote = strings.TrimSpace(*patch.VerificationNote)
	}
	if patch.CoverImage != nil {
		res.CoverImage = strings.TrimSpace(*patch.CoverImage)
	}
	if patch.GalleryImages != nil {
		res.GalleryImages = append([]string(nil), (*patch.GalleryImages)...)
	}
	if patch.Cases != nil {
		res.Cases = append([]domain.ResourceCase(nil), (*patch.Cases)...)
	}

	res.UpdatedAt = now.UTC().Format(time.RFC3339)
	s.state.Resources[id] = res
	if err := s.saveLocked(); err != nil {
		s.state.Resources[id] = prev
		return domain.Resource{}, err
	}
	return res, nil
}

// ListResources 按搜索词、类型、状态、仓库和标签过滤并返回分页结果及类型统计切面。
func (s *JSONStore) ListResources(filter domain.ListResourcesFilter) domain.ListResourcesResult {
	s.mu.RLock()
	defer s.mu.RUnlock()

	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	query := strings.ToLower(strings.TrimSpace(filter.Query))
	repoFilter := strings.ToLower(strings.TrimSpace(filter.Repo))
	tagFilter := strings.ToLower(strings.TrimSpace(filter.Tag))

	facets := domain.ResourceFacets{}
	matched := make([]domain.Resource, 0, len(s.state.Resources))

	for _, res := range s.state.Resources {
		if filter.Status != "" && res.Status != filter.Status {
			continue
		}
		if repoFilter != "" && strings.ToLower(res.Source.Repo) != repoFilter {
			continue
		}
		if tagFilter != "" && !hasTag(res.Tags, tagFilter) {
			continue
		}
		if query != "" && !matchesQuery(res, query) {
			continue
		}

		// Facets 在不按 Type 截断的前提下统计各类别数量，便于切换 Tab 时保持全局计数。
		facets.Total++
		switch res.Type {
		case domain.ResourceTypeSkill:
			facets.Skill++
		case domain.ResourceTypePrompt:
			facets.Prompt++
		case domain.ResourceTypeWorkflow:
			facets.Workflow++
		}

		if filter.Type != "" && res.Type != filter.Type {
			continue
		}
		matched = append(matched, res)
	}

	// 按最近更新时间倒序、ID 升序稳定排列。
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].UpdatedAt != matched[j].UpdatedAt {
			return matched[i].UpdatedAt > matched[j].UpdatedAt
		}
		return matched[i].ID < matched[j].ID
	})

	total := len(matched)
	totalPages := 0
	if total > 0 {
		totalPages = (total + pageSize - 1) / pageSize
	}

	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}

	summaries := make([]domain.ResourceSummary, 0, end-start)
	for _, res := range matched[start:end] {
		summaries = append(summaries, res.ToSummary())
	}

	return domain.ListResourcesResult{
		Items:      summaries,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
		Facets:     facets,
	}
}

// SaveIngestRun 保存或更新一条采集任务审计记录（保留最近 200 条以控制文件体积）。
func (s *JSONStore) SaveIngestRun(run domain.IngestRun) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	updated := false
	for i := range s.state.IngestRuns {
		if s.state.IngestRuns[i].ID == run.ID {
			s.state.IngestRuns[i] = run
			updated = true
			break
		}
	}
	if !updated {
		// 最新记录置于队首，便于列表直接倒序展示。
		s.state.IngestRuns = append([]domain.IngestRun{run}, s.state.IngestRuns...)
		if len(s.state.IngestRuns) > 200 {
			s.state.IngestRuns = s.state.IngestRuns[:200]
		}
	}
	return s.saveLocked()
}

// ListIngestRuns 返回采集历史记录列表（按时间倒序）。
func (s *JSONStore) ListIngestRuns(limit int) []domain.IngestRun {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if limit <= 0 || limit > len(s.state.IngestRuns) {
		limit = len(s.state.IngestRuns)
	}
	out := make([]domain.IngestRun, limit)
	copy(out, s.state.IngestRuns[:limit])
	return out
}

// GetIngestRunByID 根据采集任务 ID 获取单次执行详情。
func (s *JSONStore) GetIngestRunByID(id string) (domain.IngestRun, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, run := range s.state.IngestRuns {
		if run.ID == id {
			return run, nil
		}
	}
	return domain.IngestRun{}, ErrNotFound
}

// saveLocked 通过写入临时文件再原子重命名的方式持久化 JSON 数据，避免半写入损坏文件。
func (s *JSONStore) saveLocked() error {
	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建存储目录失败: %w", err)
	}

	payload, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化存储数据失败: %w", err)
	}

	tmpPath := s.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, payload, 0o644); err != nil {
		return fmt.Errorf("写入临时存储文件失败: %w", err)
	}
	if err := os.Rename(tmpPath, s.filePath); err != nil {
		return fmt.Errorf("原子替换存储文件失败: %w", err)
	}
	return nil
}

func hasTag(tags []string, expected string) bool {
	for _, t := range tags {
		if strings.ToLower(strings.TrimSpace(t)) == expected {
			return true
		}
	}
	return false
}

func matchesQuery(res domain.Resource, query string) bool {
	if strings.Contains(strings.ToLower(res.Title), query) ||
		strings.Contains(strings.ToLower(res.Description), query) ||
		strings.Contains(strings.ToLower(res.Source.Repo), query) ||
		strings.Contains(strings.ToLower(res.Source.FilePath), query) ||
		strings.Contains(strings.ToLower(res.Slug), query) {
		return true
	}
	for _, tag := range res.Tags {
		if strings.Contains(strings.ToLower(tag), query) {
			return true
		}
	}
	return false
}
