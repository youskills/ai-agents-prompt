# 产品规划与领域模型说明（P0/P1 第一里程碑）

## 1. 产品目标与阶段边界

- **目标**：建设统一的 AI Agents 资产中心（AI Skills & Prompts Hub），把分散在 GitHub 仓库中的 `Skill`、`Prompt`、`Workflow` 标准化采集、解析、沉淀，并保留完整原文、来源、License 与版本信息，供研发人员浏览/复制及后续业务系统（`sms-platform`）通过稳定 API 集成。
- **第一里程碑范围**：
  - 领域模型与状态机定义
  - GitHub 指定仓库采集与安全识别解析链路
  - 资源列表 / 详情 / 原文 / 状态流转 / 采集任务 REST API 与 OpenAPI 契约
  - 最小可运行 Web 浏览 / 详情 / 一键复制页面
- **明确不做（留待第二阶段或运维阶段）**：
  - 不修改 `/opt/sms-platform`
  - 不引入定时调度器、容器编排或生产运维部署
  - 不执行任何第三方仓库代码

## 2. 资源领域模型（`Resource`）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 稳定确定性 ID（`res_<sha256(provider+repo+file_path)前12位>`），同一仓库同路径重复采集自动幂等更新 |
| `slug` | string | 可读标识，基于标题或路径规范化生成 |
| `type` | enum | `skill` \| `prompt` \| `workflow` |
| `status` | enum | `draft` \| `active` \| `archived` \| `invalid` |
| `title` | string | 资源标题（优先取 Frontmatter `name`/`title`，其次 Markdown 一级标题，最后回退文件名） |
| `description` | string | 简短描述（优先取 Frontmatter `description`，其次首段正文摘要） |
| `tags` | string[] | 去重标签集合 |
| `raw_content` | string | **完整未改写的原文内容** |
| `content_format` | enum | `markdown` \| `yaml` \| `json` \| `text` |
| `content_sha256` | string | 原文 SHA-256 摘要，用于变更检测 |
| `source` | object | 来源追溯：`provider`、`repo`、`repo_url`、`ref`、`resolved_commit`、`file_path`、`blob_url`、`raw_url` |
| `license` | object | 许可证信息：`spdx_id`、`name`、`url`、`source`（`frontmatter` \| `repository` \| `unknown`） |
| `version` | object | 版本锚点：`tag`、`ref`、`commit_sha`、`short_sha`、`updated_at` |
| `metadata` | object | 解析附加信息：`detector_rule`、`frontmatter`（纯键值字符串映射）、`byte_size`、`line_count`、`parse_error` |
| `created_at` | string | RFC3339 首次入库时间 |
| `updated_at` | string | RFC3339 最近更新时间 |

## 3. 状态流转规则

### 3.1 资源状态（`ResourceStatus`）

- `draft`：草稿态，已解析但暂不作为默认推荐资产对外展示，可流转为 `active` 或 `archived`。
- `active`：生效态，解析校验通过，可在列表页与搜索中默认展示；可流转为 `draft` 或 `archived`。
- `archived`：归档态，已下线但保留原文与来源审计记录；可重新启用回 `active` 或 `draft`。
- `invalid`：异常态，表示文件存在但解析/校验失败（如内容为空、格式损坏），不对外正常使用；重新采集修复后可转为 `draft` 或 `active`。

### 3.2 采集任务状态（`IngestStatus`）

- `pending` -> `running` -> `succeeded` / `partial_failed` / `failed`
- 每次调用 `POST /api/v1/ingest/github` 均生成一条可审计的 `IngestRun` 记录，记录触发仓库、解析得到的精确 Commit SHA、扫描文件数、成功入库数（新增/更新）及跳过/失败原因。

## 4. 资源识别与安全解析规范

### 4.1 安全红线

1. 仅通过只读 HTTP 接口获取仓库树与原始文本内容，**绝不 clone 后执行钩子，绝不执行仓库内的 `.sh`/`.py`/`.js`/`.ts` 等任何代码**。
2. 拒绝任何包含 `..` 或绝对路径的异常路径。
3. 单文件上限 `512 KiB`，单次仓库最多拉取并解析 `200` 个候选文件，避免大仓库或二进制文件导致资源耗尽。
4. 前端展示第三方原文时严格以纯文本（`textContent`）渲染，禁止 HTML 注入执行。

### 4.2 类型识别优先级

1. **显式 Frontmatter 声明**（`type` 或 `kind` 字段为 `skill` / `prompt` / `workflow`）优先。
2. **Skill 路径规则**：文件名为 `SKILL.md`（不区分大小写）或位于 `skills/`、`.agents/skills/`、`.claude/skills/`、`.codex/skills/` 下的主说明文件（`SKILL.md` 或 `.md`）。
3. **Workflow 路径规则**：位于 `.agents/workflows/`、`.agent/workflows/`、`.windsurf/workflows/`、`workflows/`、`commands/`、`.cursor/rules/`、`rules/` 目录下的 `.md`/`.yaml`/`.yml`/`.json` 文件，或文件名匹配 `*.workflow.md` / `*.workflow.yaml` / `*.workflow.yml`。
   - **排除项**：`.github/workflows/` 属于 CI/CD 流水线配置，明确排除不纳入 Agent Workflow。
4. **Prompt 路径规则**：位于 `prompts/` 目录下的 `.md`/`.txt`/`.yaml`/`.yml`/`.json` 文件，或文件名匹配 `PROMPT.md` / `*.prompt.md` / `*.prompt.txt`。
5. 未命中以上规则的普通仓库文件（如 `README.md`、源码文件、构建脚本）将被安全跳过并计入 `skipped_files`。

## 5. Web UI/UX 单篇精选与上架

为不同案例选择适合行业的页面框架。风格参考与采集原文分别记录在案例清单中。界面可切换两种具名视觉方向，联动背景、排版、布局或面板、控件与焦点；切换保留当前任务状态。桌面与手机均验证切换和主要操作。选题同时考虑不同上游项目与作者，注明实际来源及分发许可。

设计 Demo 时从仓库根目录运行 `.claude/skills/ui-ux-pro-max/scripts/search.py`。先用行业和任务关键词执行 `--design-system`，再用 `--domain style` 核对具体风格。在 `showcase.json` 的 `project_design` 中保存工具版本、两次查询、设计参数、检索结果和实际采用的设计。每一篇在首屏展示与任务有关的行业元素，并将其与操作反馈一起验收。

`github/awesome-copilot` 的 `workflows/daily-issues-report.md` 是指定保留的单篇 Workflow。展示时使用可筛选的议题看板和可生成的日报草稿，沿用桌面、移动端与 Live Demo 验收要求。

- 新精选面向直接指导 Web 设计的 Skill 或 Prompt。候选须能指出一个可在页面观察的决定，例如阅读行长、响应式层级、表单纠错、焦点顺序或动效反馈。仅能生成提交说明、后台脚本或通用开发报告的资源不进入精选。
- 编辑固定原始仓库、路径和提交，核对分发许可与配套文件。沿用历史资产分类，原仓库识别规则继续支持普通采集。自动筛选只产生草稿，模型给出的描述不作为实测证据。
- 每篇选一个与原文有关的具体任务，用实际内容制作完整的浏览器案例。案例须说明输入、用户操作和可观察的结果。读者应能通过操作改变界面，并能在原页面比较状态或完成任务。
- 桌面和移动端分别渲染同一个 Live Demo，检查主要操作、键盘路径、文字可读性及横向溢出。预览取自通过检查的页面；更新 HTML 或截图后须重跑验收。
- 上架时记录来源版本、实测说明、操作入口和实际渲染的两端截图。先通过平台媒体路由核对三个文件，再将条目设为 `active` 和已验证。下架清理针对指定条目及其专属媒体，采集审计记录保留。
