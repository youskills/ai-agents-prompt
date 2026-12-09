import assert from 'node:assert/strict'
import { captureSite } from '../capture-site.mjs'

await captureSite(import.meta.url, async page => {
  await page.getByRole('button', { name: '短片', exact: true }).press('Enter')
  assert.equal(await page.locator('.screening').count(), 2)
  const film = page.getByRole('button', { name: '风经过楼梯 · 加入片单' })
  await film.press('Enter')
  await page.locator('#site-style').selectOption('default')
  await page.getByRole('button', { name: '我的片单' }).press('Enter')
  assert.equal(await film.getAttribute('aria-pressed'), 'true')
  await film.press('Enter')
  assert.equal(await page.locator('.screening').count(), 0)
  assert.match(await page.getByRole('status').innerText(), /当前 0 场/)
  assert.equal(await page.getByRole('button', { name: '我的片单' }).evaluate(el => el === document.activeElement), true)
})
