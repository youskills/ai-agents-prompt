import assert from 'node:assert/strict'

// 使用键盘切换行业风格，检查真实背景、响应式边界和切回后的样式。
export async function checkStyle(page) {
  const picker = page.locator('#site-style')
  const background = () => page.locator('body').evaluate(body => getComputedStyle(body).backgroundImage)
  const original = await background()
  await picker.press('End')
  assert.equal(await picker.inputValue(), 'alt')
  assert.notEqual(await background(), original)
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
  await picker.press('Home')
  assert.equal(await picker.inputValue(), 'default')
  assert.equal(await background(), original)
}
