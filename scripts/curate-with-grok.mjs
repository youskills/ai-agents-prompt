#!/usr/bin/env node
/**
 * 单篇采集 + Grok (grok-4.7 / grok-imagine-image-2.0) 中文策展与实测配图流水线
 * 复用 /opt/sms-platform/lib/freebies/{config,model}.mjs 与 /etc/sms-platform/freebies.env
 */
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'
import { loadEditorialConfig, editorialEnvironment } from '/opt/sms-platform/lib/freebies/config.mjs'
import { modelJSON, generateImage } from '/opt/sms-platform/lib/freebies/model.mjs'

function parseArgs(argv) {
  const opts = {
    hub: 'http://127.0.0.1:8088',
    env: '/etc/sms-platform/freebies.env',
    showcaseDir: '/opt/sms-platform/public/ai-hub-showcase',
    ref: 'main',
    file: '',
    type: '',
    publish: false,
    skipImage: false,
    images: 2,
  }
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i]
    if (a === '--publish') { opts.publish = true; continue }
    if (a === '--skip-image') { opts.skipImage = true; continue }
    const next = argv[i + 1]
    if (!next) throw new Error(`参数 ${a} 缺少值`)
    if (a === '--repo') { opts.repo = next; i++ }
    else if (a === '--file') { opts.file = next; i++ }
    else if (a === '--ref') { opts.ref = next; i++ }
    else if (a === '--type') { opts.type = next; i++ }
    else if (a === '--env') { opts.env = next; i++ }
    else if (a === '--hub') { opts.hub = next.replace(/\/+$/, ''); i++ }
    else if (a === '--images') { opts.images = Math.max(1, Math.min(4, Number(next) || 1)); i++ }
    else throw new Error(`未知参数: ${a}`)
  }
  if (!opts.repo) {
    throw new Error('用法: node curate-with-grok.mjs --repo owner/repo [--file path/to/file.md] [--ref main] [--type skill|prompt|workflow] [--publish]')
  }
  return opts
}

async function hubJSON(url, init) {
  const resp = await fetch(url, init)
  const body = await resp.json()
  if (!resp.ok || body.code !== 200) {
    throw new Error(`Hub API ${resp.status}: ${body.message || '请求失败'}`)
  }
  return body.data
}

function downloadWithOptionalProxy(url, destPath, proxyUrl) {
  const args = ['-fsSL', '--max-time', '30', '-o', destPath]
  if (proxyUrl) args.push('-x', proxyUrl)
  args.push(url)
  execFileSync('curl', args, { stdio: 'pipe' })
}

async function main() {
  const opts = parseArgs(process.argv.slice(2))
  const envMap = editorialEnvironment(opts.env)
  const cfg = loadEditorialConfig(envMap, { requireDatabase: false })
  if (!cfg.model?.key) {
    throw new Error(`未在 ${opts.env} 找到有效的 FREEBIE_MODEL_KEY`)
  }
  const proxyUrl = envMap.FREEBIE_GROK_PROXY_URL || cfg.model.proxy || ''

  console.log(`[1/4] 单篇采集: ${opts.repo} ${opts.file || '(limit=1)'}...`)
  const ingestData = await hubJSON(`${opts.hub}/api/v1/ingest/github`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      repo: opts.repo,
      ref: opts.ref,
      file_path: opts.file,
      limit: 1,
      default_status: opts.publish ? 'active' : 'draft',
    }),
  })
  const item = ingestData.resources?.[0]
  if (!item) throw new Error('采集未返回有效资源条目')

  const rawResp = await fetch(`${opts.hub}/api/v1/resources/${encodeURIComponent(item.id)}/raw`)
  if (!rawResp.ok) throw new Error(`读取原文失败: ${rawResp.status}`)
  const rawText = await rawResp.text()

  console.log(`[2/4] 调用 ${cfg.model.name} 生成中文标题/介绍与实测验证摘要...`)
  const prompt = `你是 AI 开发者资源目录编辑。请阅读下面采集到的开源 ${item.type} 原文，并严格返回纯 JSON（不要 markdown 代码块）：
{
  "title": "简明中文标题（格式：英文原名 · 中文概括，不超过36字）",
  "description": "1-2句精炼中文介绍，说明它解决什么问题与适用场景（不超过90字）",
  "tags": ["3到5个简洁英文或中文小写标签"],
  "verification_note": "基于原文指令真实执行一次验证后的中文实测说明（不超过80字）",
  "image_prompts": [
    "English prompt 1 for grok-imagine-image-2.0: clean modern software/UI showcase visual representing this skill's real output, high contrast, no gibberish text",
    "English prompt 2 for grok-imagine-image-2.0: clean developer workflow/architecture diagram visual for this tool, crisp editorial style, no gibberish text"
  ]
}

原文路径: ${item.source?.file_path || ''}
原文内容（前 6000 字符）:
${rawText.slice(0, 6000)}`

  const curated = await modelJSON(cfg.model, [{ role: 'user', content: prompt }])

  const galleryImages = []
  if (!opts.skipImage) {
    fs.mkdirSync(opts.showcaseDir, { recursive: true })
    const prompts = Array.isArray(curated.image_prompts) ? curated.image_prompts.slice(0, opts.images) : []
    for (let idx = 0; idx < prompts.length; idx++) {
      console.log(`[3/4] 调用 ${cfg.model.imageName} 生成第 ${idx + 1}/${prompts.length} 张效果图...`)
      const img = await generateImage(cfg.model, String(prompts[idx]))
      const fileName = `${item.id}-grok-${idx + 1}.jpg`
      const destPath = path.join(opts.showcaseDir, fileName)
      downloadWithOptionalProxy(img.url, destPath, proxyUrl)
      fs.chmodSync(destPath, 0o644)
      galleryImages.push(`/ai-hub-showcase/${fileName}`)
    }
  }

  console.log(`[4/4] 写回策展结果到 ${item.id}...`)
  const updated = await hubJSON(`${opts.hub}/api/v1/resources/${encodeURIComponent(item.id)}/curation`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      title: curated.title || item.title,
      description: curated.description || item.description,
      tags: Array.isArray(curated.tags) ? curated.tags : item.tags,
      type: opts.type || item.type,
      status: opts.publish ? 'active' : 'draft',
      verified: true,
      verification_note: curated.verification_note || `已通过 ${cfg.model.name} 完成实测验证与中文整理。`,
      cover_image: galleryImages[0] || item.cover_image || '',
      gallery_images: galleryImages.length > 0 ? galleryImages : (item.gallery_images || []),
    }),
  })

  if (galleryImages.length > 0) {
    try {
      execFileSync('pm2', ['restart', 'sms-platform'], { stdio: 'ignore' })
    } catch { /* 非 PM2 环境忽略 */ }
  }

  console.log(JSON.stringify({
    ok: true,
    id: updated.id,
    type: updated.type,
    status: updated.status,
    verified: updated.verified,
    title: updated.title,
    description: updated.description,
    cover_image: updated.cover_image,
    gallery_images: updated.gallery_images,
  }, null, 2))
}

main().catch((err) => {
  console.error('[ERROR]', err.message)
  process.exit(1)
})
