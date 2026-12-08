package ingest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jiaozhenwu/ai-agents-prompt/internal/domain"
	"github.com/jiaozhenwu/ai-agents-prompt/internal/store"
)

// ErrNoMatchingResources 表示仓库抓取成功，但未发现符合 Skill/Prompt/Workflow 规范的文件。
var ErrNoMatchingResources = errors.New("仓库中未发现符合规范的 Skill、Prompt 或 Workflow 文件")

// GitHubIngestRequest 定义触发单次仓库采集的业务入参。
type GitHubIngestRequest struct {
	Repo          string
	Ref           string
	FilePath      string
	Limit         int
	DefaultStatus domain.ResourceStatus
}

// GitHubIngestResponse 封装采集任务记录及本次更新到的资源摘要。
type GitHubIngestResponse struct {
	Run       domain.IngestRun         `json:"run"`
	Resources []domain.ResourceSummary `json:"resources"`
}

// Service 编排 GitHub 仓库元数据获取、安全解析与本地持久化落盘。
type Service struct {
	fetcher GitHubFetcher
	store   *store.JSONStore
	nowFn   func() time.Time
}

// NewService 创建采集编排服务。
func NewService(fetcher GitHubFetcher, st *store.JSONStore) *Service {
	return &Service{
		fetcher: fetcher,
		store:   st,
		nowFn:   time.Now,
	}
}

// IngestGitHubRepo 执行指定 GitHub 仓库的完整采集与解析流程，并保留审计记录。
func (s *Service) IngestGitHubRepo(ctx context.Context, req GitHubIngestRequest) (GitHubIngestResponse, error) {
	target, err := ParseGitHubRepoRef(req.Repo, req.Ref)
	if err != nil {
		return GitHubIngestResponse{}, err
	}

	defaultStatus := req.DefaultStatus
	if defaultStatus == "" {
		defaultStatus = domain.StatusActive
	}
	if !defaultStatus.IsValid() || defaultStatus == domain.StatusInvalid {
		return GitHubIngestResponse{}, fmt.Errorf("%w: default_status 仅支持 draft、active 或 archived", ErrInvalidRepoInput)
	}

	now := s.nowFn()
	run := domain.NewIngestRun(newRunID(now), target.FullName(), target.Ref, now)

	meta, err := s.fetcher.FetchRepoMeta(ctx, target)
	if err != nil {
		return s.failRun(run, err)
	}

	resolvedRef := target.Ref
	if resolvedRef == "" {
		resolvedRef = meta.DefaultBranch
	}
	run.ResolvedRef = resolvedRef

	commitSHA, err := s.fetcher.ResolveCommit(ctx, target, resolvedRef)
	if err != nil {
		return s.failRun(run, err)
	}
	run.ResolvedCommit = commitSHA

	// 标签查询失败不应阻断主采集流程，仅作为增强版本展示信息。
	latestTag, _ := s.fetcher.FetchLatestTag(ctx, target)

	entries, err := s.fetcher.FetchTree(ctx, target, commitSHA)
	if err != nil {
		return s.failRun(run, err)
	}
	run.ScannedFiles = len(entries)

	targetFilePath := strings.TrimPrefix(strings.TrimSpace(req.FilePath), "/")
	maxCount := maxCandidateFiles
	if req.Limit > 0 && req.Limit < maxCount {
		maxCount = req.Limit
	}

	candidates := make([]CandidateMatch, 0)
	for _, entry := range entries {
		if targetFilePath != "" {
			if entry.Path != targetFilePath {
				run.SkippedCount++
				continue
			}
			cand, matched := ClassifyCandidatePath(entry.Path)
			if !matched {
				// 指定单篇路径时允许显式采集任意安全文本文件，默认归类为 prompt 以便人工复核。
				if !isSafeRepoPath(entry.Path) {
					run.FailedCount++
					run.Items = append(run.Items, domain.IngestItemResult{
						FilePath: entry.Path,
						Action:   "failed",
						Reason:   "文件路径不安全，已跳过",
					})
					continue
				}
				cand = CandidateMatch{
					Path:         entry.Path,
					HintType:     domain.ResourceTypePrompt,
					DetectorRule: "explicit:file_path",
				}
			}
			if entry.Size > maxRawFileBytes {
				run.FailedCount++
				run.Items = append(run.Items, domain.IngestItemResult{
					FilePath:     entry.Path,
					Action:       "failed",
					ResourceType: cand.HintType,
					Reason:       fmt.Sprintf("文件体积超过 %d 字节上限", maxRawFileBytes),
				})
				continue
			}
			candidates = append(candidates, cand)
			break
		}

		cand, matched := ClassifyCandidatePath(entry.Path)
		if !matched {
			run.SkippedCount++
			continue
		}
		if entry.Size > maxRawFileBytes {
			run.FailedCount++
			run.Items = append(run.Items, domain.IngestItemResult{
				FilePath:     entry.Path,
				Action:       "failed",
				ResourceType: cand.HintType,
				Reason:       fmt.Sprintf("文件体积超过 %d 字节上限", maxRawFileBytes),
			})
			continue
		}
		candidates = append(candidates, cand)
		if len(candidates) >= maxCount {
			break
		}
	}

	run.MatchedFiles = len(candidates)
	if run.MatchedFiles == 0 && run.FailedCount == 0 {
		run.Status = domain.IngestFailed
		run.ErrorMessage = ErrNoMatchingResources.Error()
		run.FinishedAt = s.nowFn().UTC().Format(time.RFC3339)
		_ = s.store.SaveIngestRun(run)
		return GitHubIngestResponse{Run: run, Resources: []domain.ResourceSummary{}}, ErrNoMatchingResources
	}

	summaries := make([]domain.ResourceSummary, 0, len(candidates))
	for _, cand := range candidates {
		rawContent, fetchErr := s.fetcher.FetchRawFile(ctx, target, commitSHA, cand.Path)
		if fetchErr != nil {
			run.FailedCount++
			run.Items = append(run.Items, domain.IngestItemResult{
				FilePath:     cand.Path,
				Action:       "failed",
				ResourceType: cand.HintType,
				Reason:       fetchErr.Error(),
			})
			continue
		}

		parsedRes, parseErr := ParseResource(ParseResourceInput{
			Target:         target,
			RequestedRef:   target.Ref,
			ResolvedRef:    resolvedRef,
			ResolvedCommit: commitSHA,
			LatestTag:      latestTag,
			RepoMeta:       meta,
			Candidate:      cand,
			RawContent:     rawContent,
			DefaultStatus:  defaultStatus,
			Now:            s.nowFn(),
		})
		if parseErr != nil {
			run.FailedCount++
			run.Items = append(run.Items, domain.IngestItemResult{
				FilePath:     cand.Path,
				Action:       "failed",
				ResourceType: cand.HintType,
				Reason:       parseErr.Error(),
			})
			continue
		}

		action, savedRes, saveErr := s.store.UpsertResource(parsedRes)
		if saveErr != nil {
			run.FailedCount++
			run.Items = append(run.Items, domain.IngestItemResult{
				FilePath:     cand.Path,
				Action:       "failed",
				ResourceType: parsedRes.Type,
				Reason:       saveErr.Error(),
			})
			continue
		}

		switch action {
		case "created":
			run.CreatedCount++
		case "updated":
			run.UpdatedCount++
		case "unchanged":
			run.UnchangedCount++
		}

		run.Items = append(run.Items, domain.IngestItemResult{
			FilePath:     cand.Path,
			Action:       action,
			ResourceID:   savedRes.ID,
			ResourceType: savedRes.Type,
		})
		summaries = append(summaries, savedRes.ToSummary())
	}

	if run.FailedCount > 0 && (run.CreatedCount+run.UpdatedCount+run.UnchangedCount) == 0 {
		run.Status = domain.IngestFailed
	} else if run.FailedCount > 0 {
		run.Status = domain.IngestPartialFailed
	} else {
		run.Status = domain.IngestSucceeded
	}
	run.FinishedAt = s.nowFn().UTC().Format(time.RFC3339)

	if err := s.store.SaveIngestRun(run); err != nil {
		return GitHubIngestResponse{}, fmt.Errorf("保存采集记录失败: %w", err)
	}

	return GitHubIngestResponse{
		Run:       run,
		Resources: summaries,
	}, nil
}

func (s *Service) failRun(run domain.IngestRun, err error) (GitHubIngestResponse, error) {
	run.Status = domain.IngestFailed
	run.ErrorMessage = err.Error()
	run.FinishedAt = s.nowFn().UTC().Format(time.RFC3339)
	_ = s.store.SaveIngestRun(run)
	return GitHubIngestResponse{Run: run, Resources: []domain.ResourceSummary{}}, err
}

func newRunID(now time.Time) string {
	var buf [4]byte
	_, _ = rand.Read(buf[:])
	return fmt.Sprintf("run_%s_%s", now.UTC().Format("20060102150405"), hex.EncodeToString(buf[:]))
}
