import assert from 'node:assert/strict'
import { captureSite } from '../capture-site.mjs'

await captureSite(import.meta.url, async page => {
  await page.getByRole('button', { name: '生成乘车凭据' }).press('Enter')
  const passenger = page.getByRole('textbox', { name: '乘客姓名' })
  assert.equal(await passenger.getAttribute('aria-invalid'), 'true')
  assert.equal(await passenger.evaluate(el => el === document.activeElement), true)
  await passenger.fill('林禾')
  await page.getByRole('radio', { name: '轮椅空间' }).press('Space')
  await page.locator('#site-style').selectOption('default')
  assert.ok(await page.getByRole('radio', { name: '轮椅空间' }).isChecked())
  await page.getByRole('button', { name: '生成乘车凭据' }).press('Enter')
  assert.match(await page.locator('.result').innerText(), /林禾.*AL 207.*轮椅空间/)
})
