import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFileSync, writeFileSync } from 'node:fs'
import { chromium } from 'playwright-core'
import { checkStyle } from '../check-style.mjs'

const local = new URL('./index.html', import.meta.url)
const target = process.argv[2] || local.href
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH })
try {
  for (const [name, width, height] of [['desktop', 1440, 1000], ['mobile', 390, 844]]) {
    const page = await browser.newPage({ viewport: { width, height } })
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    await page.goto(target)
    await checkStyle(page)
    await page.locator('#site-style').selectOption('alt')
    assert.equal(await page.title(), 'Issue Desk · 工作日议题日报')
    assert.equal(await page.locator('.hours i').count(), 24)
    assert.equal(await page.locator('#activity-total').innerText(), '6 次创建或关闭')
    for (const [category, count] of [['新增', 3], ['已关闭', 3], ['待跟进', 2], ['全部', 8]]) {
      await page.getByRole('button', { name: new RegExp(category) }).click()
      assert.equal(await page.locator('details').count(), count)
    }
    await page.locator('summary').first().press('Enter')
    assert.match(await page.locator('details[open] .notes').innerText(), /Insiders update/)
    const include = page.getByRole('checkbox')
    for (const enabled of [false, true]) {
      await include.setChecked(enabled)
      await page.getByRole('button', { name: /生成 Markdown/ }).press('Enter')
      const draft = await page.getByRole('textbox').inputValue()
      assert.ok(draft.startsWith('# [daily-report] 2026-12-09 · microsoft/vscode\n标签：report'))
      assert.equal(draft.includes('## 待跟进'), enabled)
      assert.equal((draft.match(/https:\/\/github.com\/microsoft\/vscode\/issues\//g) || []).length, enabled ? 8 : 6)
      await page.getByRole('button', { name: '选中全文' }).click()
      assert.equal(await page.getByRole('textbox').evaluate(el => el.selectionEnd - el.selectionStart), draft.length)
      await page.keyboard.press('Escape')
      assert.equal(await page.locator('dialog[open]').count(), 0)
    }
    await page.goto(target)
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    assert.deepEqual(errors, [])
    if (target === local.href) await page.screenshot({ path: new URL(`./${name}.png`, local).pathname, fullPage: name === 'mobile' })
    await page.close()
  }
  if (target === local.href) {
    const hashes = Object.fromEntries(['index.html', 'desktop.png', 'mobile.png'].map(name => [name,
      createHash('sha256').update(readFileSync(new URL(name, local))).digest('hex')]))
    writeFileSync(new URL('capture.json', local), JSON.stringify(hashes, null, 2) + '\n')
  }
  console.log('Desktop and mobile passed: categories, issue details, draft contents, keyboard, selection and overflow.')
} finally {
  await browser.close()
}
