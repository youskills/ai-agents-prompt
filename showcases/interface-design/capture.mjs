import assert from 'node:assert/strict'
import { captureSite } from '../capture-site.mjs'

await captureSite(import.meta.url, async page => {
  await page.getByRole('button', { name: '宽松复核 20px' }).press('Enter')
  assert.equal(await page.evaluate(() => document.documentElement.dataset.density), 'airy')

  await page.getByRole('button', { name: '待放行', exact: true }).press('Enter')
  assert.equal(await page.locator('#queue-count').innerText(), '显示 3 艘')

  await page.getByRole('button', { name: /MT 潮汐星/ }).click()
  assert.equal(await page.locator('#detail-name').innerText(), 'MT 潮汐星')

  await page.locator('#site-style').selectOption('default')
  assert.equal(await page.locator('#detail-name').innerText(), 'MT 潮汐星')
  assert.equal(await page.evaluate(() => document.documentElement.dataset.density), 'airy')

  await page.getByRole('button', { name: '签发靠泊指令' }).press('Enter')
  assert.match(await page.locator('#status-log').innerText(), /已签发靠泊指令.*MT 潮汐星.*B-02/)
  assert.equal(await page.locator('#count-cleared').innerText(), '2')
  assert.equal(await page.locator('#count-pending').innerText(), '2')
})
