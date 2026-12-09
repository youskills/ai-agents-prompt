# AI Skills & Prompts Hub

面向多 Agent 研发体系的 **Skill / Prompt / Workflow 资源中心（P0/P1 第一里程碑）**。
提供 GitHub 指定仓库的安全只读采集、资源识别解析、原文与溯源元数据留存、标准化 REST API 契约以及最小浏览/详情/一键复制页面，后续第二阶段将按稳定 API 契约嵌入 `sms-platform`。

## 第一里程碑已实现能力

1. **资源领域模型与生命周期状态**（详见 [docs/PRODUCT_AND_DOMAIN.md](docs/PRODUCT_AND_DOMAIN.md)）
   - 支持资源类型：`skill`、`prompt`、`workflow`
   - 支持资源状态：`draft`、`active`、`archived`、`invalid`（含受控状态流转校验）
   - 完整保留：**原文（`raw_content`）**、**来源（仓库/分支/精确 Commit SHA/文件路径/Blob URL）**、**License（SPDX/名称/来源）**、**版本（Tag/Ref/Commit SHA/Short SHA）**。
2. **GitHub 仓库安全采集与识别解析链路**
   - 通过 GitHub REST API（仓库元信息 + License + 递归文件树）与 Raw 文件接口拉取公开仓库内容。
   - **安全边界**：第三方仓库内容严格只作为纯文本数据解析，不执行任何仓库内脚本、命令或钩子，防止路径穿越与超大文件内存溢出。
   - 支持 YAML Frontmatter（只做安全键值提取）与目录/文件名规则识别 `Skill` / `Prompt` / `Workflow`，并自动过滤 `.github/workflows/` 等非 Agent 业务型的 CI 文件。
3. **稳定 API 契约与统一响应规范**
   - 权威接口定义：[api/openapi.json](api/openapi.json)
   - 可读接口文档：[api/API.md](api/API.md)
   - 统一 Envelope：`{ "code": 200, "message": "成功", "data": ... }`（`/api/v1/resources/{id}/raw` 按纯文本协议返回原文）。
4. **最小浏览 / 详情 / 复制 Web 页面**
   - 由服务端内嵌静态页面直接提供访问（`GET /`），支持关键词搜索、类型筛选、状态筛选、GitHub 仓库一键采集、资源详情抽屉、来源/License/版本展示及一键复制原文。

## Web UI/UX 精选

新精选遵循 [Web UI/UX 采集标准](docs/PRODUCT_AND_DOMAIN.md#5-web-uiux-单篇精选与上架)。`showcases/better-typography/` 包含可交互排版校样、浏览器验收脚本、双端截图和固定版本的来源说明。安装后的 Skill 同时包含参考文档与许可证。

在安装开发依赖并准备 Chromium 后，可重新验收案例。在连接 Hub 的发布主机运行最后一条命令即可同步验收过的媒体并上架。

```bash
npm ci
CHROMIUM_PATH=/path/to/chrome node showcases/better-typography/capture.mjs
node scripts/curate-with-grok.mjs --showcase showcases/better-typography --publish
```

## 目录结构

```text
.
├── api/
│   ├── API.md                  # 同步自 OpenAPI 的接口说明
│   └── openapi.json            # 权威 OpenAPI 3.0.3 接口契约
├── cmd/
│   └── hub-server/             # HTTP 服务入口
├── docs/
│   └── PRODUCT_AND_DOMAIN.md   # 产品范围、领域模型与安全解析规范
├── internal/
│   ├── api/                    # HTTP 路由、统一响应 Envelope、错误码、Handler
│   ├── config/                 # 集中配置读取与校验
│   ├── domain/                 # 资源与采集任务的领域模型及状态流转规则
│   ├── ingest/                 # GitHub 采集客户端与安全识别解析器
│   └── store/                  # 并发安全、原子落盘的本地 JSON 存储
└── web/                        # 最小浏览/详情/复制前端静态页面（go:embed 打包）
```

## 快速启动

环境要求：Go 1.24+（仅使用 Go 标准库，无需额外数据库或外部构建工具）。

```bash
# 1. 运行全部单元测试与集成测试
go test ./...

# 2. 编译并启动服务（默认监听 :8080，数据保存在 ./data/hub.json）
go run ./cmd/hub-server
```

启动后访问：
- Web 页面：`http://127.0.0.1:8080/`
- 健康检查：`http://127.0.0.1:8080/healthz`
- 资源列表：`http://127.0.0.1:8080/api/v1/resources`

### 示例：通过 API 采集指定 GitHub 仓库

```bash
curl -X POST http://127.0.0.1:8080/api/v1/ingest/github \
  -H "Content-Type: application/json" \
  -d '{"repo":"anthropics/skills"}'
```

## 分阶段边界说明

- **第一阶段（当前）**：独立可运行的 Hub 服务与稳定 API 契约；不修改 `/opt/sms-platform`，不部署运维基础设施。
- **第二阶段（待契约确认后开启）**：在 `sms-platform`（Next.js）中基于 `api/openapi.json` 集成浏览、检索与工作流分发能力。
