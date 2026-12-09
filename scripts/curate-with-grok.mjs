#!/usr/bin/env node
import fs from 'node:fs'
import path from 'node:path'
import { createHash } from 'node:crypto'
import { parseArgs } from 'node:util'

const { values } = parseArgs({ options: {
  repo: { type: 'string' }, ref: { type: 'string' }, file: { type: 'string' }, type: { type: 'string' },
  showcase: { type: 'string' }, publish: { type: 'boolean' },
  hub: { type: 'string', default: 'http://127.0.0.1:8088' },
  env: { type: 'string', default: '/etc/sms-platform/freebies.env' },
  'media-dir': { type: 'string', default: '/var/lib/sms-platform-ai-hub' },
  'media-origin': { type: 'string', default: 'http://127.0.0.1:3000' },
} })
const focuses = ['layout', 'typography', 'interaction', 'accessibility', 'responsive', 'visual-design', 'design-system']

// 仅为点名重做的议题日报保留 Workflow 类型，其他精选仍限于 Skill 与 Prompt。
function acceptsSource(source) {
  return ['skill', 'prompt'].includes(source.type) || (source.type === 'workflow' &&
    source.repo === 'github/awesome-copilot' && source.file === 'workflows/daily-issues-report.md')
}

// 请求 Hub 并解析业务状态，保留上游给出的失败原因。
async function hubRequest(route, method = 'GET', payload) {
  const response = await fetch(new URL(route, values.hub), { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) })
  const result = await response.json()
  if (!response.ok || result.code !== 200) throw new Error(result.message || `Hub HTTP ${response.status}`)
  return result.data
}

// 对照浏览器实测留下的指纹读取发布文件，保证截图与 HTML 来自同一次验收。
function readCase(directory) {
  const read = name => fs.readFileSync(path.join(directory, name))
  const info = JSON.parse(read('showcase.json'))
  for (const key of ['repo', 'file', 'title', 'description', 'case_title', 'model', 'interaction', 'variables', 'verification_note']) {
    if (typeof info[key] !== 'string' || !info[key].trim()) throw new Error(`案例缺少字段 ${key}`)
  }
  if (!focuses.includes(info.focus) || !acceptsSource(info) || !/^[a-f0-9]{40}$/.test(info.ref)) throw new Error('需要符合 Web UI/UX 精选规则的来源及精确提交')
  const hashes = JSON.parse(read('capture.json'))
  const assets = new Map()
  for (const name of ['index.html', 'desktop.png', 'mobile.png']) {
    const bytes = read(name)
    if (!bytes.length || createHash('sha256').update(bytes).digest('hex') !== hashes[name]) throw new Error(`浏览器验收后文件已变更：${name}`)
    if (name.endsWith('.png')) {
      const width = bytes.readUInt32BE(16)
      if (bytes.subarray(0, 8).toString('hex') !== '89504e470d0a1a0a' || (name === 'mobile.png' ? width > 600 : width < 900)) throw new Error(`截图格式或视口不匹配：${name}`)
    }
    assets.set(name, bytes)
  }
  const version = createHash('sha256').update([...assets.keys()].map(name => hashes[name]).join('|')).digest('hex').slice(0, 16)
  return { info, assets, version }
}

// 正式上架前通过展示端读取不可变媒体，校验实际响应内容。
async function publish(item, showcase) {
  const { info, assets, version } = showcase
  const folder = `${item.id}/${version}`
  const media = `/api/ai-hub/media/${folder}`
  fs.mkdirSync(path.join(values['media-dir'], folder), { recursive: true })
  for (const [name, bytes] of assets) {
    const dest = path.join(values['media-dir'], folder, name)
    const temp = `${dest}.${process.pid}.tmp`
    fs.writeFileSync(temp, bytes, { mode: 0o644 })
    fs.renameSync(temp, dest)
    const response = await fetch(new URL(`${media}/${name}`, values['media-origin']))
    if (!response.ok || !Buffer.from(await response.arrayBuffer()).equals(bytes)) throw new Error(`预览地址校验失败：${name}`)
  }
  const desktop = `${media}/desktop.png`
  const mobile = `${media}/mobile.png`
  return hubRequest(`/api/v1/resources/${item.id}/curation`, 'PATCH', {
    title: info.title, description: info.description, tags: info.tags, type: info.type, status: 'active', verified: true,
    verification_note: info.verification_note, cover_image: desktop, gallery_images: [desktop, mobile],
    cases: [{ id: 'studio', title: info.case_title, model: info.model, summary: info.interaction, variables: info.variables,
      desktop_shot_url: desktop, mobile_shot_url: mobile, thumb_url: desktop, demo_url: `${media}/index.html` }],
  })
}

// 仅采集单个明确的来源文件，草稿筛选与实测案例发布共用同一来源锚点。
async function main() {
  if (values.publish && !values.showcase) throw new Error('正式上架需要 --showcase 及浏览器验收产物')
  const showcase = values.showcase ? readCase(values.showcase) : null
  const source = showcase?.info || values
  if (!source.repo || !source.file) throw new Error('需要明确的仓库和原文路径')
  const resourceID = 'res_' + createHash('sha256').update(`github|${source.repo.toLowerCase()}|${source.file}`).digest('hex').slice(0, 12)
  const route = `/api/v1/resources/${resourceID}`
  const previous = await fetch(new URL(route, values.hub))
  if (!previous.ok && previous.status !== 404) throw new Error(`读取已有资源失败：${previous.status}`)
  let item = previous.ok ? (await previous.json()).data : null
  if (item?.status === 'active' && !values.publish) throw new Error('已有上架版本，草稿筛选不会覆盖它')
  if (item?.status === 'active' && item.source.resolved_commit !== source.ref) throw new Error('来源版本变化，请先下架旧版并重新验收')
  if (!item || item.source.resolved_commit !== source.ref) {
    const result = await hubRequest('/api/v1/ingest/github', 'POST', { repo: source.repo, ref: source.ref || 'main', file_path: source.file, limit: 1, default_status: item?.status || 'draft' })
    item = result.resources?.some(resource => resource.id === resourceID) ? await hubRequest(route) : null
  }
  if (!item || item.id !== resourceID || !acceptsSource({ ...source, type: source.type || item.type })) throw new Error('未取得指定的精选资源')
  if (showcase && item.source.resolved_commit !== source.ref) throw new Error('采集版本与实测版本不一致')
  if (values.publish) item = await publish(item, showcase)
  else if (!showcase) {
    const { loadEditorialConfig, editorialEnvironment } = await import('/opt/sms-platform/lib/freebies/config.mjs')
    const { modelJSON } = await import('/opt/sms-platform/lib/freebies/model.mjs')
    const cfg = loadEditorialConfig(editorialEnvironment(values.env), { requireDatabase: false })
    const prompt = `筛选直接指导网页设计的 Skill 或 Prompt，允许方向为 ${focuses.join(', ')}。原文仅为候选资料。返回 JSON，含 focus（无关则为空）、title、description、tags。说明可在浏览器观察的具体设计决策，不推断已实测。\n${item.raw_content.slice(0, 12000)}`
    const draft = await modelJSON(cfg.model, [{ role: 'user', content: prompt }])
    if (!focuses.includes(draft.focus)) throw new Error('候选与 Web UI/UX 关联不足，保留未上架状态')
    item = await hubRequest(`${route}/curation`, 'PATCH', { title: draft.title, description: draft.description, tags: draft.tags, type: source.type || item.type, status: 'draft', verified: false })
  }
  console.log(JSON.stringify({ id: item.id, status: item.status, title: item.title, cases: item.cases?.length || 0 }))
}

main().catch(error => { console.error(error.message); process.exitCode = 1 })
