# AI Skills & Prompts Hub API 文档

本文档与权威接口契约 [openapi.json](openapi.json) 保持严格一致，作为第一里程碑及后续第二阶段嵌入 `sms-platform` 的稳定接口依据。

## 1. 统一响应与错误码约定

除纯文本原文接口 `GET /api/v1/resources/{id}/raw` 外，所有 JSON 接口统一返回以下 Envelope：

```json
{
  "code": 200,
  "message": "成功提示",
  "data": {}
}
```

| 业务码 `code` | HTTP 状态 | 语义说明 |
| --- | --- | --- |
| `200` | `200` | 请求成功 |
| `40001` | `400` | 请求参数格式错误、枚举非法或分页越界 |
| `40401` | `404` | 资源、采集记录或目标 GitHub 仓库/分支不存在 |
| `40901` | `409` | 资源状态流转不合法 |
| `42201` | `422` | 仓库可访问，但未识别出符合规范的 Skill / Prompt / Workflow |
| `50201` | `502` | GitHub 上游接口异常或触发限流 |
| `50001` | `500` | 服务内部错误（隐藏底层堆栈，细节记录至服务端日志） |

---

## 2. System 模块

### 2.1 健康检查

- **Method & Path**：`GET /healthz`
- **响应示例**：

```json
{
  "code": 200,
  "message": "服务运行正常",
  "data": {
    "status": "ok",
    "service": "ai-agents-prompt-hub",
    "version": "0.1.0-m1"
  }
}
```

---

## 3. Resources 模块

### 3.1 获取资源列表

- **Method & Path**：`GET /api/v1/resources`
- **Query 参数**：
  - `q`（string，可选）：搜索标题、描述、标签、仓库或路径
  - `type`（string，可选）：`skill` | `prompt` | `workflow`
  - `status`（string，可选）：`draft` | `active` | `archived` | `invalid` | `all`
  - `repo`（string，可选）：精确匹配 `owner/repo`
  - `tag`（string，可选）：按标签过滤
  - `page`（integer，可选，默认 `1`）
  - `page_size`（integer，可选，默认 `20`，最大 `100`）
- **响应**：`data` 包含 `items`（`ResourceSummary[]`，不含超大 `raw_content`）、`total`、`page`、`page_size`、`total_pages` 及 `facets`（`total` / `skill` / `prompt` / `workflow`）。

### 3.2 获取资源详情

- **Method & Path**：`GET /api/v1/resources/{id}`
- **Path 参数**：`id`（资源唯一 ID）
- **响应**：`data` 返回完整 `ResourceDetail`（包含 `raw_content`、`source`、`license`、`version`、`metadata`、`created_at`、`updated_at`）。

### 3.3 获取资源纯文本原文（协议例外）

- **Method & Path**：`GET /api/v1/resources/{id}/raw`
- **说明**：直接返回 `Content-Type: text/plain; charset=utf-8` 原始文本，不包裹 JSON Envelope；若资源不存在则返回 `404` JSON 错误（`code=40401`）。

### 3.4 更新资源状态

- **Method & Path**：`PATCH /api/v1/resources/{id}/status`
- **Body**：

```json
{
  "status": "archived"
}
```

- **合法流转**：`draft <-> active`，`active <-> archived`，`draft -> archived / invalid`，`invalid -> draft / archived`。

---

## 4. Ingest 模块

### 4.1 采集指定 GitHub 仓库

- **Method & Path**：`POST /api/v1/ingest/github`
- **Body**：

```json
{
  "repo": "anthropics/skills",
  "ref": "main",
  "default_status": "active"
}
```

- **说明**：
  - `repo` 支持 `owner/repo` 或 `https://github.com/owner/repo`。
  - `ref` 可选，留空自动使用仓库默认分支。
  - `default_status` 可选，支持 `draft`、`active`、`archived`（默认 `active`）。
  - 返回本次 `run` 审计记录及 `resources` 摘要列表。

### 4.2 查询采集历史列表与详情

- `GET /api/v1/ingest/runs?limit=20`：按时间倒序返回近期采集任务记录。
- `GET /api/v1/ingest/runs/{id}`：返回单次采集任务明细，包含逐文件的 `created` / `updated` / `unchanged` / `failed` 状态。
