import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { readFileSync, writeFileSync } from 'node:fs'
import { chromium } from 'playwright-core'
import { checkStyle } from '../check-style.mjs'

const local = new URL('./index.html', import.meta.url)
const target = process.argv[2] || local.href
const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH })
try {
  for (const [name, width, height] of [['desktop', 1440, 980], ['mobile', 390, 844]]) {
    const page = await browser.newPage({ viewport: { width, height } })
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    await page.goto(target)
    await checkStyle(page)
    await page.locator('#site-style').selectOption('alt')
    assert.equal(await page.title(), 'Counterform — a working type specimen')
    await page.getByRole('button', { name: 'Original' }).click()
    assert.equal(await page.locator('.copy').evaluate(el => getComputedStyle(el).lineHeight), '19.04px')
    await page.getByRole('button', { name: 'Refined' }).press('Enter')
    assert.equal(await page.locator('time').first().evaluate(el => getComputedStyle(el).fontVariantNumeric), 'tabular-nums')
    const slider = page.getByRole('slider')
    await slider.press('Home')
    const narrow = await page.locator('.copy').boundingBox()
    await slider.press('End')
    assert.equal(await page.locator('#value').textContent(), '75 ch')
    if (name === 'desktop') assert.ok((await page.locator('.copy').boundingBox()).width > narrow.width + 200)
    await page.getByRole('link', { name: 'Reading proof' }).click()
    assert.ok(page.url().endsWith('#reading'))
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
  console.log('Desktop and mobile passed: typesetting, keyboard, measure, navigation and overflow.')
} finally {
  await browser.close()
}
