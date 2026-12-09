import assert from 'node:assert/strict'
import { captureSite } from '../capture-site.mjs'

await captureSite(import.meta.url, async page => {
  assert.equal(await page.locator('#planet').innerText(), 'Saturn')
  const image = page.locator('#visual')
  await page.getByRole('button', { name: /木星/ }).press('Enter')
  assert.equal(await page.locator('#code').innerText(), 'PIA02873')
  await image.evaluate(img => img.decode())
  assert.equal(await image.evaluate(img => img.naturalWidth), 640)
  await page.getByRole('checkbox').check()
  await page.getByRole('button', { name: /土星/ }).press('Enter')
  assert.equal(await page.locator('#code').innerText(), 'PIA11141')
  assert.equal(await image.evaluate(img => img.getAnimations().length), 0)
  await page.emulateMedia({ reducedMotion: 'reduce' }); await page.reload()
  assert.equal(await page.getByRole('checkbox').isChecked(), true)
  await page.emulateMedia({ reducedMotion: 'no-preference' })
})
