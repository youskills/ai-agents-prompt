# AI Skills & Prompts Hub — UI 设计决策记录（UI/UX Pro Max 版）

## 1. 设计体系来源
- 本地已安装 `ui-ux-pro-max` skill（`/root/.agents/skills/ui-ux-pro-max/`），并通过 `scripts/search.py --design-system --variance 7 --motion 5 --density 4` 生成完整设计规范。
- **风格定位**：**Luminous Light Glassmorphism + SaaS Product Showcase**（对标 `uupm.cc` 现代开发者产品展厅质感，兼顾高可读性与交互演示体验）。

## 2. 色彩与排版系统
- **核心色板**：
  - Primary：`#2563EB`（Hover `#1D4ED8`）
  - Accent / CTA：`#EA580C`（与 `#2563EB` 组成蓝橙渐变主标题及环境光晕）
  - Success / Verified：`#0F9F83`
  - Warning / Unverified：`#B45309`
  - Canvas：`#F8FAFC` + 柔和蓝/橙径向环境光晕与极淡点阵网格
  - Code / IDE Surface：`#0F172A` / `#1E293B`（用于 CLI 预览条、交互演示窗口与详情页原文代码区）
- **字体配对**：`Plus Jakarta Sans` + `JetBrains Mono` + 中文系统无衬线回退（`PingFang SC` / `Noto Sans SC` / `Microsoft YaHei`），统计数字启用 `tabular-nums`。

## 3. 核心视觉元素与交互演示
1. **悬浮毛玻璃胶囊导航栏**：固定顶部悬浮，将「采集 GitHub 仓库」收纳至右上角弹窗触发器，释放首屏产品展厅空间。
2. **Product Showcase Hero**：生态兼容标签条（Claude Code / Cursor / Antigravity / Codex / Windsurf / GitHub Copilot）、蓝橙渐变大标题、暗色交互式 CLI 命令条（支持一键复制）、双 CTA 与 4 列带图标毛玻璃 KPI 统计卡。
3. **实时结构演示区（Live Structure Preview）**：内置 `SKILL.md` / `System Prompt` / `Workflow YAML` 三标签切换，左侧为 macOS/IDE 风格暗色代码窗（支持一键复制），右侧为溯源与安全说明卡。
4. **顶部色条区分的资源卡片网格**：桌面 3 列 / 平板 2 列 / 移动 1 列；卡片按类型（Skill 蓝 / Prompt 绿 / Workflow 橙）区分顶部 3px 渐变强调条，内嵌开发者路径/版本代码条、验证徽章、标签、License 与快捷复制/详情 CTA。
5. **详情页暗色 IDE 原文查看器**：结合浅色纸面信息头、溯源 2 列网格与暗色高对比代码查看器，强化阅读与复制体验。

## 4. 隔离与可访问性边界
- `sms-platform/app/ai-hub/ai-hub.css` 严格隔离在 `.ai-hub-page` 下，不影响站内接码、支付与会员中心；保留 `:focus-visible`、`prefers-reduced-motion` 与移动端 `44px` 触控热区。
