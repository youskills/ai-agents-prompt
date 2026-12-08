package api

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jiaozhenwu/ai-agents-prompt/internal/domain"
	"github.com/jiaozhenwu/ai-agents-prompt/internal/ingest"
	"github.com/jiaozhenwu/ai-agents-prompt/internal/store"
)

// Server 聚合资源存储、采集服务与静态 Web 资源，对外暴露统一 HTTP 路由。
type Server struct {
	store          *store.JSONStore
	ingestService  *ingest.Service
	allowedOrigins map[string]struct{}
	webFS          fs.FS
	version        string
}

// NewServer 构建 HTTP 服务路由处理器；webFS 允许为空（纯 API 测试场景）。
func NewServer(st *store.JSONStore, ing *ingest.Service, allowedOrigins []string, webFS fs.FS, version string) *Server {
	origins := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		trimmed := strings.TrimSpace(o)
		if trimmed != "" {
			origins[trimmed] = struct{}{}
		}
	}
	if version == "" {
		version = "0.1.0-m1"
	}
	return &Server{
		store:          st,
		ingestService:  ing,
		allowedOrigins: origins,
		webFS:          webFS,
		version:        version,
	}
}

// Handler 返回挂载全部 API、CORS 中间件与前端静态页面的 http.Handler。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /api/v1/resources", s.handleListResources)
	mux.HandleFunc("GET /api/v1/resources/{id}", s.handleGetResource)
	mux.HandleFunc("GET /api/v1/resources/{id}/raw", s.handleGetResourceRaw)
	mux.HandleFunc("PATCH /api/v1/resources/{id}/status", s.handleUpdateResourceStatus)
	mux.HandleFunc("PATCH /api/v1/resources/{id}/curation", s.handleUpdateResourceCuration)
	mux.HandleFunc("POST /api/v1/ingest/github", s.handleIngestGitHub)
	mux.HandleFunc("GET /api/v1/ingest/runs", s.handleListIngestRuns)
	mux.HandleFunc("GET /api/v1/ingest/runs/{id}", s.handleGetIngestRun)

	if s.webFS != nil {
		fileServer := http.FileServer(http.FS(s.webFS))
		mux.Handle("GET /", fileServer)
	}

	return s.withCORS(mux)
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSONSuccess(w, http.StatusOK, "服务运行正常", map[string]any{
		"status":  "ok",
		"service": "ai-agents-prompt-hub",
		"version": s.version,
	})
}

func (s *Server) handleListResources(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	var resType domain.ResourceType
	if rawType := strings.TrimSpace(q.Get("type")); rawType != "" {
		resType = domain.ResourceType(rawType)
		if !resType.IsValid() {
			writeJSONError(w, r, newBadRequestError("type 参数仅支持 skill、prompt 或 workflow", nil))
			return
		}
	}

	var status domain.ResourceStatus
	if rawStatus := strings.TrimSpace(q.Get("status")); rawStatus != "" {
		if rawStatus != "all" {
			status = domain.ResourceStatus(rawStatus)
			if !status.IsValid() {
				writeJSONError(w, r, newBadRequestError("status 参数仅支持 draft、active、archived、invalid 或 all", nil))
				return
			}
		}
	}

	page := 1
	if rawPage := strings.TrimSpace(q.Get("page")); rawPage != "" {
		v, err := strconv.Atoi(rawPage)
		if err != nil || v < 1 {
			writeJSONError(w, r, newBadRequestError("page 必须是大于等于 1 的整数", err))
			return
		}
		page = v
	}

	pageSize := 20
	if rawSize := strings.TrimSpace(q.Get("page_size")); rawSize != "" {
		v, err := strconv.Atoi(rawSize)
		if err != nil || v < 1 || v > 100 {
			writeJSONError(w, r, newBadRequestError("page_size 必须是 1 到 100 之间的整数", err))
			return
		}
		pageSize = v
	}

	result := s.store.ListResources(domain.ListResourcesFilter{
		Query:    q.Get("q"),
		Type:     resType,
		Status:   status,
		Repo:     q.Get("repo"),
		Tag:      q.Get("tag"),
		Page:     page,
		PageSize: pageSize,
	})
	writeJSONSuccess(w, http.StatusOK, "获取资源列表成功", result)
}

func (s *Server) handleGetResource(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSONError(w, r, newBadRequestError("资源 ID 不能为空", nil))
		return
	}
	res, err := s.store.GetResourceByID(id)
	if err != nil {
		writeJSONError(w, r, err)
		return
	}
	writeJSONSuccess(w, http.StatusOK, "获取资源详情成功", res)
}

// handleGetResourceRaw 按纯文本协议直接返回资源原文，不套用 JSON Envelope。
func (s *Server) handleGetResourceRaw(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSONError(w, r, newBadRequestError("资源 ID 不能为空", nil))
		return
	}
	res, err := s.store.GetResourceByID(id)
	if err != nil {
		writeJSONError(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, res.RawContent)
}

func (s *Server) handleUpdateResourceStatus(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSONError(w, r, newBadRequestError("资源 ID 不能为空", nil))
		return
	}

	var body struct {
		Status string `json:"status"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSONError(w, r, newBadRequestError("请求体必须是合法的 JSON，且包含目标 status", err))
		return
	}

	target := domain.ResourceStatus(strings.TrimSpace(body.Status))
	if !target.IsValid() {
		writeJSONError(w, r, newBadRequestError("status 仅支持 draft、active、archived 或 invalid", nil))
		return
	}

	updated, err := s.store.UpdateResourceStatus(id, target, time.Now())
	if err != nil {
		writeJSONError(w, r, err)
		return
	}
	writeJSONSuccess(w, http.StatusOK, "更新资源状态成功", updated)
}

func (s *Server) handleUpdateResourceCuration(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSONError(w, r, newBadRequestError("资源 ID 不能为空", nil))
		return
	}

	var body struct {
		Title            *string                `json:"title"`
		Description      *string                `json:"description"`
		Tags             *[]string              `json:"tags"`
		Type             *domain.ResourceType   `json:"type"`
		Status           *domain.ResourceStatus `json:"status"`
		Verified         *bool                  `json:"verified"`
		VerificationNote *string                `json:"verification_note"`
		CoverImage       *string                `json:"cover_image"`
		GalleryImages    *[]string              `json:"gallery_images"`
		Cases            *[]domain.ResourceCase `json:"cases"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSONError(w, r, newBadRequestError("请求体必须是合法的 JSON", err))
		return
	}
	if body.Type != nil && !body.Type.IsValid() {
		writeJSONError(w, r, newBadRequestError("type 仅支持 skill、prompt 或 workflow", nil))
		return
	}
	if body.Status != nil && !body.Status.IsValid() {
		writeJSONError(w, r, newBadRequestError("status 仅支持 draft、active、archived 或 invalid", nil))
		return
	}

	updated, err := s.store.UpdateResourceCuration(id, store.ResourceCurationPatch{
		Title:            body.Title,
		Description:      body.Description,
		Tags:             body.Tags,
		Type:             body.Type,
		Status:           body.Status,
		Verified:         body.Verified,
		VerificationNote: body.VerificationNote,
		CoverImage:       body.CoverImage,
		GalleryImages:    body.GalleryImages,
		Cases:            body.Cases,
	}, time.Now())
	if err != nil {
		writeJSONError(w, r, err)
		return
	}
	writeJSONSuccess(w, http.StatusOK, "更新资源策展信息成功", updated)
}

func (s *Server) handleIngestGitHub(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Repo          string `json:"repo"`
		Ref           string `json:"ref"`
		FilePath      string `json:"file_path"`
		Limit         int    `json:"limit"`
		DefaultStatus string `json:"default_status"`
	}
	if err := decodeJSONBody(r, &body); err != nil {
		writeJSONError(w, r, newBadRequestError("请求体必须是合法的 JSON，并填写 repo 字段", err))
		return
	}

	result, err := s.ingestService.IngestGitHubRepo(r.Context(), ingest.GitHubIngestRequest{
		Repo:          body.Repo,
		Ref:           body.Ref,
		FilePath:      body.FilePath,
		Limit:         body.Limit,
		DefaultStatus: domain.ResourceStatus(strings.TrimSpace(body.DefaultStatus)),
	})
	if err != nil {
		writeJSONError(w, r, err)
		return
	}
	writeJSONSuccess(w, http.StatusOK, "GitHub 仓库采集解析完成", result)
}

func (s *Server) handleListIngestRuns(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		v, err := strconv.Atoi(rawLimit)
		if err != nil || v < 1 || v > 100 {
			writeJSONError(w, r, newBadRequestError("limit 必须是 1 到 100 之间的整数", err))
			return
		}
		limit = v
	}

	runs := s.store.ListIngestRuns(limit)
	writeJSONSuccess(w, http.StatusOK, "获取采集记录列表成功", map[string]any{
		"items": runs,
		"total": len(runs),
	})
}

func (s *Server) handleGetIngestRun(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSONError(w, r, newBadRequestError("采集记录 ID 不能为空", nil))
		return
	}
	run, err := s.store.GetIngestRunByID(id)
	if err != nil {
		writeJSONError(w, r, err)
		return
	}
	writeJSONSuccess(w, http.StatusOK, "获取采集记录详情成功", run)
}

func (s *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			if _, ok := s.allowedOrigins["*"]; ok {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else if _, ok := s.allowedOrigins[origin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func decodeJSONBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1024*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}
