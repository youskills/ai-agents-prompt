package ingest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jiaozhenwu/ai-agents-prompt/internal/domain"
)

// CandidateMatch 描述命中采集筛选规则的候选文件及其初步分类依据。
type CandidateMatch struct {
	Path         string
	HintType     domain.ResourceType
	DetectorRule string
}

var slugCleanPattern = regexp.MustCompile(`[^a-z0-9]+`)

// ClassifyCandidatePath 根据仓库内相对路径判断是否属于 Skill / Prompt / Workflow 候选文件。
// 明确排除 .github/workflows/ 等 CI 配置及依赖目录，避免将构建脚本误认为 Agent 资产。
func ClassifyCandidatePath(filePath string) (CandidateMatch, bool) {
	norm := strings.TrimSpace(filePath)
	if !isSafeRepoPath(norm) {
		return CandidateMatch{}, false
	}

	lower := strings.ToLower(norm)
	for _, excluded := range []string{".git/", "node_modules/", "vendor/", "dist/", "build/", ".github/workflows/"} {
		if strings.HasPrefix(lower, excluded) || strings.Contains(lower, "/"+excluded) {
			return CandidateMatch{}, false
		}
	}

	ext := strings.ToLower(path.Ext(lower))
	switch ext {
	case ".md", ".markdown", ".txt", ".yaml", ".yml", ".json":
	default:
		return CandidateMatch{}, false
	}

	base := strings.ToLower(path.Base(lower))

	// 1. Skill 识别：任意目录下的 SKILL.md，或 skills/ 顶层目录下的单个 Markdown 文件。
	if base == "skill.md" {
		return CandidateMatch{Path: norm, HintType: domain.ResourceTypeSkill, DetectorRule: "filename:skill.md"}, true
	}
	if isDirectChildOfAnyDir(lower, []string{"skills", ".agents/skills", ".claude/skills", ".codex/skills"}) &&
		(ext == ".md" || ext == ".markdown") && base != "readme.md" {
		return CandidateMatch{Path: norm, HintType: domain.ResourceTypeSkill, DetectorRule: "dir:skills"}, true
	}

	// 2. Workflow 识别：Agent 工作流/规则/命令目录，或 *.workflow.* 命名文件。
	if strings.HasSuffix(base, ".workflow.md") || strings.HasSuffix(base, ".workflow.yaml") || strings.HasSuffix(base, ".workflow.yml") {
		return CandidateMatch{Path: norm, HintType: domain.ResourceTypeWorkflow, DetectorRule: "suffix:workflow"}, true
	}
	if isUnderAnyDir(lower, []string{
		".agents/workflows",
		".agent/workflows",
		".windsurf/workflows",
		"workflows",
		"commands",
		".cursor/rules",
		"rules",
	}) && base != "readme.md" {
		return CandidateMatch{Path: norm, HintType: domain.ResourceTypeWorkflow, DetectorRule: "dir:workflows_or_rules"}, true
	}

	// 3. Prompt 识别：prompts/ 目录或 PROMPT.md / *.prompt.* 命名文件。
	if base == "prompt.md" || strings.HasSuffix(base, ".prompt.md") || strings.HasSuffix(base, ".prompt.txt") {
		return CandidateMatch{Path: norm, HintType: domain.ResourceTypePrompt, DetectorRule: "filename:prompt"}, true
	}
	if isUnderAnyDir(lower, []string{"prompts", "prompt"}) && base != "readme.md" {
		return CandidateMatch{Path: norm, HintType: domain.ResourceTypePrompt, DetectorRule: "dir:prompts"}, true
	}

	return CandidateMatch{}, false
}

// ParseResourceInput 封装解析单份仓库文本所需的全部上下文。
type ParseResourceInput struct {
	Target         RepoTarget
	RequestedRef   string
	ResolvedRef    string
	ResolvedCommit string
	LatestTag      string
	RepoMeta       RepoMeta
	Candidate      CandidateMatch
	RawContent     string
	DefaultStatus  domain.ResourceStatus
	Now            time.Time
}

// ParseResource 将第三方仓库文本纯静态解析为 Resource 领域对象，绝不执行其中任何内容。
func ParseResource(in ParseResourceInput) (domain.Resource, error) {
	if !utf8.ValidString(in.RawContent) || strings.ContainsRune(in.RawContent, 0) {
		return domain.Resource{}, fmt.Errorf("文件内容包含非法二进制字节或非 UTF-8 编码")
	}

	trimmed := strings.TrimSpace(in.RawContent)
	if trimmed == "" {
		return domain.Resource{}, fmt.Errorf("文件内容为空")
	}

	fm, fmTags, body := extractFrontmatter(in.RawContent)

	resType := in.Candidate.HintType
	detectorRule := in.Candidate.DetectorRule
	if explicit := strings.ToLower(strings.TrimSpace(firstNonEmpty(fm["type"], fm["kind"]))); explicit != "" {
		candidateType := domain.ResourceType(explicit)
		if candidateType.IsValid() {
			resType = candidateType
			detectorRule = "frontmatter:type"
		}
	}

	title := extractTitle(fm, body, in.Candidate.Path)
	description := extractDescription(fm, body)
	tags := mergeTags(fmTags, fm["category"], string(resType))
	format := detectContentFormat(in.Candidate.Path)

	sum := sha256.Sum256([]byte(in.RawContent))
	contentSHA := hex.EncodeToString(sum[:])

	licenseInfo := resolveLicense(fm, in.RepoMeta)
	shortSHA := in.ResolvedCommit
	if len(shortSHA) > 7 {
		shortSHA = shortSHA[:7]
	}

	tag := strings.TrimSpace(firstNonEmpty(fm["version"], in.LatestTag))
	nowStr := in.Now.UTC().Format(time.RFC3339)

	status := in.DefaultStatus
	if !status.IsValid() {
		status = domain.StatusActive
	}

	blobURL := fmt.Sprintf("%s/blob/%s/%s", in.Target.RepoURL(), in.ResolvedCommit, escapeRepoPath(in.Candidate.Path))
	rawURL := fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s", in.Target.FullName(), in.ResolvedCommit, escapeRepoPath(in.Candidate.Path))

	return domain.Resource{
		ID:            domain.BuildResourceID("github", in.Target.FullName(), in.Candidate.Path),
		Slug:          buildSlug(title, in.Candidate.Path),
		Type:          resType,
		Status:        status,
		Title:         title,
		Description:   description,
		Tags:          tags,
		RawContent:    in.RawContent,
		ContentFormat: format,
		ContentSHA256: contentSHA,
		Source: domain.SourceInfo{
			Provider:       "github",
			Repo:           in.Target.FullName(),
			RepoURL:        in.Target.RepoURL(),
			Ref:            in.ResolvedRef,
			ResolvedCommit: in.ResolvedCommit,
			FilePath:       in.Candidate.Path,
			BlobURL:        blobURL,
			RawURL:         rawURL,
		},
		License: licenseInfo,
		Version: domain.VersionInfo{
			Tag:       tag,
			Ref:       in.ResolvedRef,
			CommitSHA: in.ResolvedCommit,
			ShortSHA:  shortSHA,
			UpdatedAt: nowStr,
		},
		Metadata: domain.ResourceMetadata{
			DetectorRule: detectorRule,
			Frontmatter:  fm,
			ByteSize:     len(in.RawContent),
			LineCount:    countLines(in.RawContent),
		},
		CreatedAt: nowStr,
		UpdatedAt: nowStr,
	}, nil
}

// extractFrontmatter 安全地提取 Markdown 顶部 YAML Frontmatter 键值对及 tags 列表，不执行任何 YAML 标签。
func extractFrontmatter(raw string) (map[string]string, []string, string) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return nil, nil, raw
	}

	endIdx := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			endIdx = i
			break
		}
	}
	if endIdx == -1 {
		return nil, nil, raw
	}

	fm := make(map[string]string)
	var tags []string
	var activeListKey string

	for _, line := range lines[1:endIdx] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		// 处理 YAML `- item` 缩进列表项（当前重点提取 tags）。
		if strings.HasPrefix(trimmed, "- ") && activeListKey == "tags" {
			item := unquoteYAML(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")))
			if item != "" {
				tags = append(tags, item)
			}
			continue
		}

		colonIdx := strings.IndexRune(trimmed, ':')
		if colonIdx <= 0 {
			activeListKey = ""
			continue
		}

		key := strings.ToLower(strings.TrimSpace(trimmed[:colonIdx]))
		val := strings.TrimSpace(trimmed[colonIdx+1:])
		if val == "" {
			activeListKey = key
			continue
		}
		activeListKey = ""

		if key == "tags" && strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
			inner := strings.TrimSuffix(strings.TrimPrefix(val, "["), "]")
			for _, part := range strings.Split(inner, ",") {
				item := unquoteYAML(strings.TrimSpace(part))
				if item != "" {
					tags = append(tags, item)
				}
			}
			continue
		}

		cleaned := unquoteYAML(val)
		if key == "tags" {
			for _, part := range strings.Split(cleaned, ",") {
				item := strings.TrimSpace(part)
				if item != "" {
					tags = append(tags, item)
				}
			}
		} else if cleaned != "" && cleaned != "|" && cleaned != ">" {
			fm[key] = cleaned
		}
	}

	body := strings.Join(lines[endIdx+1:], "\n")
	if len(fm) == 0 {
		fm = nil
	}
	return fm, tags, body
}

func unquoteYAML(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func extractTitle(fm map[string]string, body, filePath string) string {
	if t := strings.TrimSpace(firstNonEmpty(fm["name"], fm["title"])); t != "" {
		return t
	}
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") {
			heading := strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			if heading != "" {
				return heading
			}
		}
	}
	base := path.Base(filePath)
	if strings.EqualFold(base, "SKILL.md") {
		parent := path.Base(path.Dir(filePath))
		if parent != "." && parent != "/" && parent != "" {
			return parent
		}
	}
	ext := path.Ext(base)
	return strings.TrimSuffix(base, ext)
}

func extractDescription(fm map[string]string, body string) string {
	if desc := strings.TrimSpace(fm["description"]); desc != "" {
		return truncateRunes(desc, 240)
	}
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "---") {
			continue
		}
		trimmed = strings.TrimLeft(trimmed, ">-* ")
		if trimmed != "" {
			return truncateRunes(trimmed, 240)
		}
	}
	return "暂无描述"
}

func resolveLicense(fm map[string]string, repoMeta RepoMeta) domain.LicenseInfo {
	if fmLic := strings.TrimSpace(fm["license"]); fmLic != "" {
		return domain.LicenseInfo{
			SPDXID: fmLic,
			Name:   fmLic,
			URL:    repoMeta.LicenseURL,
			Source: "frontmatter",
		}
	}
	if repoMeta.LicenseSPDX != "" || repoMeta.LicenseName != "" {
		spdx := repoMeta.LicenseSPDX
		if spdx == "" {
			spdx = "NOASSERTION"
		}
		name := repoMeta.LicenseName
		if name == "" {
			name = spdx
		}
		return domain.LicenseInfo{
			SPDXID: spdx,
			Name:   name,
			URL:    repoMeta.LicenseURL,
			Source: "repository",
		}
	}
	return domain.LicenseInfo{
		SPDXID: "UNKNOWN",
		Name:   "未声明许可证",
		Source: "unknown",
	}
}

func detectContentFormat(filePath string) domain.ContentFormat {
	switch strings.ToLower(path.Ext(filePath)) {
	case ".md", ".markdown":
		return domain.FormatMarkdown
	case ".yaml", ".yml":
		return domain.FormatYAML
	case ".json":
		return domain.FormatJSON
	default:
		return domain.FormatText
	}
}

func mergeTags(fmTags []string, extra ...string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(fmTags)+len(extra))
	appendTag := func(raw string) {
		cleaned := strings.TrimSpace(raw)
		if cleaned == "" {
			return
		}
		key := strings.ToLower(cleaned)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, cleaned)
	}
	for _, t := range fmTags {
		appendTag(t)
	}
	for _, t := range extra {
		appendTag(t)
	}
	return out
}

func buildSlug(title, filePath string) string {
	raw := strings.ToLower(strings.TrimSpace(title))
	slug := strings.Trim(slugCleanPattern.ReplaceAllString(raw, "-"), "-")
	if slug != "" {
		return slug
	}
	fallback := strings.ToLower(strings.TrimSuffix(path.Base(filePath), path.Ext(filePath)))
	slug = strings.Trim(slugCleanPattern.ReplaceAllString(fallback, "-"), "-")
	if slug == "" {
		return "resource"
	}
	return slug
}

func isDirectChildOfAnyDir(lowerPath string, dirs []string) bool {
	parent := strings.ToLower(path.Dir(lowerPath))
	for _, d := range dirs {
		if parent == d || strings.HasSuffix(parent, "/"+d) {
			return true
		}
	}
	return false
}

func isUnderAnyDir(lowerPath string, dirs []string) bool {
	for _, d := range dirs {
		if strings.HasPrefix(lowerPath, d+"/") || strings.Contains(lowerPath, "/"+d+"/") {
			return true
		}
	}
	return false
}

func countLines(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(strings.ReplaceAll(s, "\r\n", "\n"), "\n") + 1
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + "..."
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
