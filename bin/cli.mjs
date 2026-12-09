#!/usr/bin/env node
/**
 * AI Skills & Prompts Hub 一键导入 CLI（零第三方依赖）
 * 用法：
 *   npx github:youskills/ai-agents-prompt list
 *   npx github:youskills/ai-agents-prompt add <slug> [--target agents|claude|cursor|codex]
 */
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const CATALOG_DIR = path.resolve(__dirname, '..', 'catalog')
const INDEX_PATH = path.join(CATALOG_DIR, 'index.json')

function loadCatalog() {
  if (!fs.existsSync(INDEX_PATH)) {
    throw new Error('未找到 catalog/index.json，请先运行导出脚本同步资源目录。')
  }
  const raw = JSON.parse(fs.readFileSync(INDEX_PATH, 'utf8'))
  return Array.isArray(raw.items) ? raw.items : []
}

function printHelp() {
  console.log(`
AI Skills & Prompts Hub CLI

用法:
  npx github:youskills/ai-agents-prompt list
  npx github:youskills/ai-agents-prompt add <slug> [--target agents|claude|cursor|codex] [--force]

参数:
  --target  安装目标目录（默认 agents -> .agents/）
            agents  -> .agents/skills|<type>/<slug>/
            claude  -> .claude/skills|<type>/<slug>/
            cursor  -> .cursor/rules/<slug>.md
            codex   -> .codex/skills|<type>/<slug>/
  --force   若本地已存在同名文件则覆盖
`)
}

function resolveDestination(cwd, item, target) {
  const slug = item.slug
  const ext = path.extname(item.file) || '.md'
  if (target === 'cursor') {
    return path.join(cwd, '.cursor', 'rules', `${slug}${ext}`)
  }
  const rootDir = target === 'claude' ? '.claude' : target === 'codex' ? '.codex' : '.agents'
  if (item.type === 'skill') {
    return path.join(cwd, rootDir, 'skills', slug, 'SKILL.md')
  }
  if (item.type === 'workflow') {
    return path.join(cwd, rootDir, 'workflows', `${slug}${ext}`)
  }
  return path.join(cwd, rootDir, 'prompts', `${slug}${ext}`)
}

// 保留配套文档的相对路径，使 Skill 原文中的多层引用在安装后仍可打开。
function bundleFiles(root, relative = '') {
  return fs.readdirSync(path.join(root, relative), { withFileTypes: true }).flatMap(entry => {
    const name = path.join(relative, entry.name)
    if (entry.isDirectory()) return bundleFiles(root, name)
    return entry.isFile() ? [name] : []
  })
}

// 列出目录资源，或按名称、别名及资源 ID 将原文复制到目标目录。
function main() {
  const args = process.argv.slice(2)
  const cmd = args[0]

  if (!cmd || cmd === '-h' || cmd === '--help') {
    printHelp()
    return
  }

  const items = loadCatalog()

  if (cmd === 'list' || cmd === 'ls') {
    if (items.length === 0) {
      console.log('当前目录暂无可导入资源。')
      return
    }
    console.log(`\n共 ${items.length} 个已验证可导入资源：\n`)
    for (const item of items) {
      console.log(`  [${item.type.padEnd(8)}] ${item.slug.padEnd(36)} ${item.title}`)
    }
    console.log('\n一键导入示例:')
    console.log(`  npx github:youskills/ai-agents-prompt add ${items[0].slug}\n`)
    return
  }

  if (cmd === 'add' || cmd === 'install') {
    const slug = args[1]
    if (!slug) {
      console.error('请指定要导入的资源 slug，例如: add better-typography')
      process.exit(1)
    }

    let target = 'agents'
    let force = false
    for (let i = 2; i < args.length; i++) {
      if (args[i] === '--force' || args[i] === '-f') force = true
      else if (args[i] === '--target' || args[i] === '-t') {
        target = String(args[i + 1] || 'agents').toLowerCase()
        i++
      }
    }

    const requestedName = slug.toLowerCase()
    const promptName = requestedName.replace(/-prompt$/, '')
    const found = items.find(item => item.id === slug || item.slug.toLowerCase() === requestedName)
      ?? items.find(item => item.type === 'prompt' && item.slug.toLowerCase().replace(/-prompt$/, '') === promptName)
    if (!found) {
      console.error(`未找到资源「${slug}」。可运行 list 查看所有可用 slug。`)
      process.exit(1)
    }

    const srcPath = path.join(CATALOG_DIR, found.file)
    if (!fs.existsSync(srcPath)) {
      console.error(`源文件缺失: ${found.file}`)
      process.exit(1)
    }

    const bundle = path.resolve(CATALOG_DIR, '..', 'bundles', found.id)
    const companions = fs.existsSync(bundle) ? bundleFiles(bundle) : []
    const destPath = target === 'cursor' && companions.length
      ? path.join(process.cwd(), '.cursor', 'rules', found.slug, 'SKILL.md')
      : resolveDestination(process.cwd(), found, target)
    const files = [[srcPath, destPath], ...companions.map(name => [path.join(bundle, name), path.join(path.dirname(destPath), name)])]
    const conflict = files.find(([, dest]) => fs.existsSync(dest))
    if (conflict && !force) {
      console.error(`目标文件已存在: ${path.relative(process.cwd(), conflict[1])}（如需覆盖请加 --force）`)
      process.exit(1)
    }

    for (const [source, destination] of files) {
      fs.mkdirSync(path.dirname(destination), { recursive: true })
      fs.copyFileSync(source, destination)
    }

    console.log(`✓ 已导入 [${found.type.toUpperCase()}] ${found.title}`)
    console.log(`  写入路径: ${path.relative(process.cwd(), destPath)}`)
    if (found.source_repo) console.log(`  原始出处: https://github.com/${found.source_repo}`)
    if (found.license) console.log(`  许可证:   ${found.license}`)
    return
  }

  console.error(`未知命令: ${cmd}`)
  printHelp()
  process.exit(1)
}

main()
