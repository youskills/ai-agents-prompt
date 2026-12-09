import assert from 'node:assert/strict'
import { captureSite } from '../capture-site.mjs'

await captureSite(import.meta.url, async page => {
  await page.locator('.frame img').evaluate(img => img.decode())
  const sample = page.locator('#pigment')
  assert.match(await sample.innerText(), /云层 #[0-9A-F]{6}/)
  await page.getByRole('button', { name: '切换笔触' }).press('Enter')
  assert.match(await sample.innerText(), /柏树 #[0-9A-F]{6}/)
  const walls = new Set()
  for (const name of ['陶土', '苔绿', '岩蓝']) {
    const button = page.getByRole('button', { name })
    await button.press('Enter')
    assert.equal(await button.getAttribute('aria-pressed'), 'true')
    walls.add(await page.locator('.room').evaluate(el => getComputedStyle(el).backgroundColor))
  }
  assert.equal(walls.size, 3)
  const slider = page.getByRole('slider')
  await slider.press('Home')
  assert.equal(await page.locator('#inkCode').textContent(), '#ffffff')
  assert.ok(parseFloat(await page.locator('#ratio').innerText()) >= 4.5)
  await slider.press('End')
  assert.equal(await page.locator('#inkCode').textContent(), '#000000')
  assert.equal(await page.locator('#ratio').innerText(), '21.00:1')
  assert.equal(await page.locator('#status').innerText(), 'AAA · 正文')
})
