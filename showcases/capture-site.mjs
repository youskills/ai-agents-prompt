import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFileSync, writeFileSync } from 'node:fs'
import { chromium } from 'playwright-core'
import { checkStyle } from './check-style.mjs'

// 在两个视口执行案例自身的交互验收；仅本地渲染生成截图和发布指纹。
export async function captureSite(moduleUrl, exercise) {
  const local = new URL('index.html', moduleUrl)
  const target = process.argv[2] || local.href
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH })
  try {
    for (const [name, width, height] of [['desktop', 1440, 1000], ['mobile', 390, 844]]) {
      const page = await browser.newPage({ viewport: { width, height }, reducedMotion: 'no-preference' })
      const errors = []
      page.on('pageerror', error => errors.push(error.message))
      await page.goto(target)
      await checkStyle(page)
      await page.locator('#site-style').selectOption('alt')
      await exercise(page)
      await page.goto(target)
      await page.locator('img').evaluateAll(images => Promise.all(images.map(img => img.decode())))
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
      assert.deepEqual(errors, [])
      if (target === local.href) await page.screenshot({ path: new URL(`${name}.png`, local).pathname, fullPage: true })
      await page.close()
    }
    if (target === local.href) {
      const hashes = Object.fromEntries(['index.html', 'desktop.png', 'mobile.png'].map(name => [name,
        createHash('sha256').update(readFileSync(new URL(name, local))).digest('hex')]))
      writeFileSync(new URL('capture.json', local), JSON.stringify(hashes, null, 2) + '\n')
    }
    console.log('双端交互、影像解码与横向溢出检查通过。')
  } finally {
    await browser.close()
  }
}
