package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/jiaozhenwu/ai-agents-prompt/internal/ingest"
	"github.com/jiaozhenwu/ai-agents-prompt/internal/store"
)

// 集中定义项目业务状态码，禁止在各 Handler 中散落硬编码状态值。
const (
	CodeSuccess       = 200
	CodeBadRequest    = 40001
	CodeNotFound      = 40401
	CodeConflict      = 40901
	CodeUnprocessable = 42201
	CodeUpstreamError = 50201
	CodeInternalError = 50001
)

// Envelope 是所有普通 JSON 接口的统一响应外层结构。
type Envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

// AppError 表示受控的业务或上游错误，包含 HTTP 状态、业务码及允许公开的中文提示。
type AppError struct {
	HTTPStatus    int
	Code          int
	PublicMessage string
	Cause         error
}

func (e *AppError) Error() string {
	if e.Cause != nil {
		return e.PublicMessage + ": " + e.Cause.Error()
	}
	return e.PublicMessage
}

func (e *AppError) Unwrap() error {
	return e.Cause
}

func newBadRequestError(msg string, cause error) *AppError {
	return &AppError{
		HTTPStatus:    http.StatusBadRequest,
		Code:          CodeBadRequest,
		PublicMessage: msg,
		Cause:         cause,
	}
}

func newNotFoundError(msg string, cause error) *AppError {
	return &AppError{
		HTTPStatus:    http.StatusNotFound,
		Code:          CodeNotFound,
		PublicMessage: msg,
		Cause:         cause,
	}
}

func newConflictError(msg string, cause error) *AppError {
	return &AppError{
		HTTPStatus:    http.StatusConflict,
		Code:          CodeConflict,
		PublicMessage: msg,
		Cause:         cause,
	}
}

func newUnprocessableError(msg string, cause error) *AppError {
	return &AppError{
		HTTPStatus:    http.StatusUnprocessableEntity,
		Code:          CodeUnprocessable,
		PublicMessage: msg,
		Cause:         cause,
	}
}

func newUpstreamError(msg string, cause error) *AppError {
	return &AppError{
		HTTPStatus:    http.StatusBadGateway,
		Code:          CodeUpstreamError,
		PublicMessage: msg,
		Cause:         cause,
	}
}

func newInternalError(cause error) *AppError {
	return &AppError{
		HTTPStatus:    http.StatusInternalServerError,
		Code:          CodeInternalError,
		PublicMessage: "服务内部处理失败，请稍后重试或查看服务日志",
		Cause:         cause,
	}
}

// mapDomainError 将采集与存储层错误收敛映射为统一对外错误，防止泄漏底层异常原文。
func mapDomainError(err error) *AppError {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr
	}
	switch {
	case errors.Is(err, ingest.ErrInvalidRepoInput):
		return newBadRequestError("仓库参数格式无效，请检查 owner/repo 或分支名称", err)
	case errors.Is(err, store.ErrNotFound):
		return newNotFoundError("请求的资源或采集记录不存在", err)
	case errors.Is(err, ingest.ErrRepoNotFound):
		return newNotFoundError("目标 GitHub 仓库或分支不存在，请确认仓库公开且名称正确", err)
	case errors.Is(err, store.ErrInvalidTransition):
		return newConflictError("当前状态不允许执行该流转操作，请刷新后重试", err)
	case errors.Is(err, ingest.ErrNoMatchingResources):
		return newUnprocessableError("仓库访问成功，但未识别到符合 Skill、Prompt 或 Workflow 规范的文件", err)
	case errors.Is(err, ingest.ErrRateLimited):
		return newUpstreamError("GitHub 接口访问达到限流，请稍后再试或配置 GITHUB_TOKEN", err)
	case errors.Is(err, ingest.ErrUpstreamFailure):
		return newUpstreamError("拉取 GitHub 仓库数据时上游响应异常，请稍后重试", err)
	default:
		return newInternalError(err)
	}
}

func writeJSONSuccess(w http.ResponseWriter, status int, message string, data any) {
	if message == "" {
		message = "成功"
	}
	writeEnvelope(w, status, Envelope{
		Code:    CodeSuccess,
		Message: message,
		Data:    data,
	})
}

func writeJSONError(w http.ResponseWriter, r *http.Request, err error) {
	appErr := mapDomainError(err)
	if appErr.HTTPStatus >= 500 && appErr.Cause != nil {
		log.Printf("[ERROR] %s %s -> code=%d cause=%v", r.Method, r.URL.Path, appErr.Code, appErr.Cause)
	}
	writeEnvelope(w, appErr.HTTPStatus, Envelope{
		Code:    appErr.Code,
		Message: appErr.PublicMessage,
		Data:    nil,
	})
}

func writeEnvelope(w http.ResponseWriter, httpStatus int, env Envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(httpStatus)
	if err := json.NewEncoder(w).Encode(env); err != nil {
		log.Printf("[ERROR] 写入 JSON 响应失败: %v", err)
	}
}
