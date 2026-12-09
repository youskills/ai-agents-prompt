#!/usr/bin/env node
/**
 * 将已验证且生效中(active)的 hub.json 资源导出为标准 GitHub catalog/ 目录结构与 catalog/index.json，
 * 供 `npx github:youskills/ai-agents-prompt add <slug>` 直接一键导入。
 */
import fs from 'node:fs'
import path from 'node:path'

const hubFile = process.argv[2] || '/opt/ai-agents-prompt/data/hub.json'
const outDir = process.argv[3] || '/opt/ai-agents-prompt/catalog'

const data = JSON.parse(fs.readFileSync(hubFile, 'utf8'))
const resources = Object.values(data.resources || {})
  .filter((r) => r && r.status === 'active')
  .sort((a, b) => String(a.slug || a.id).localeCompare(String(b.slug || b.id)))

fs.rmSync(outDir, { recursive: true, force: true })
fs.mkdirSync(outDir, { recursive: true })

const indexItems = []

for (const r of resources) {
  const slug = String(r.slug || r.id)
    .toLowerCase()
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/^-+|-+$/g, '') || r.id
  const ext = r.content_format === 'yaml' ? '.yaml' : r.content_format === 'json' ? '.json' : '.md'

  let relFile
  if (r.type === 'skill') {
    relFile = path.posix.join('skills', slug, 'SKILL.md')
  } else if (r.type === 'workflow') {
    relFile = path.posix.join('workflows', `${slug}${ext}`)
  } else {
    relFile = path.posix.join('prompts', `${slug}${ext}`)
  }

  const absFile = path.join(outDir, relFile)
  fs.mkdirSync(path.dirname(absFile), { recursive: true })
  fs.writeFileSync(absFile, r.raw_content || '', 'utf8')

  indexItems.push({
    id: r.id,
    slug,
    type: r.type,
    title: r.title,
    description: r.description,
    verified: Boolean(r.verified),
    file: relFile,
    source_repo: r.source?.repo || '',
    source_path: r.source?.file_path || '',
    source_commit: r.source?.resolved_commit || '',
    content_sha256: r.content_sha256 || '',
    license: r.license?.spdx_id || 'UNKNOWN',
    updated_at: r.updated_at || '',
  })
}

fs.writeFileSync(
  path.join(outDir, 'index.json'),
  JSON.stringify({ generated_at: new Date().toISOString(), count: indexItems.length, items: indexItems }, null, 2) + '\n',
  'utf8'
)

console.log(`Exported ${indexItems.length} resources into ${outDir}`)
