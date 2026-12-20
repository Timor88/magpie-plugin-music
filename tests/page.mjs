import { chromium } from 'playwright-core'
import { spawn } from 'node:child_process'
import { tmpdir } from 'node:os'
import { mkdtempSync, readFileSync, readdirSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { createServer } from 'node:net'
import { createServer as httpServer } from 'node:http'
import { setTimeout as sleep } from 'node:timers/promises'
import assert from 'node:assert/strict'

const root = mkdtempSync(join(tmpdir(), 'music-page-'))
const free = createServer()
await new Promise((done) => free.listen(0, '127.0.0.1', done))
const { port } = free.address()
await new Promise((done) => free.close(done))
const base = 'http://127.0.0.1:' + port
const child = spawn(
  resolve('bin/' + process.platform + '-' + process.arch + '/music-api'),
  ['-child', '-port', String(port), '-downloads', join(root, 'audio')],
  { cwd: root, env: { ...process.env, HOME: root }, stdio: ['pipe', 'ignore', 'inherit'] },
)
let browser
const shell = httpServer((req, res) => {
  if (req.url === '/_magpie/bridge.js') {
    res.writeHead(200, { 'Content-Type': 'text/javascript' })
    return res.end('window.magpie={options:{get:async()=>({port:' + port + '})}}')
  }
  const type = {
    '/index.html': 'text/html',
    '/boot.js': 'text/javascript',
    '/icon.svg': 'image/svg+xml',
  }[req.url]
  if (type) {
    res.writeHead(200, {
      'Content-Type': type,
      'Content-Security-Policy': "connect-src 'none'; sandbox allow-scripts",
    })
    return res.end(readFileSync('page' + req.url))
  }
  res.writeHead(200, { 'Content-Type': 'text/html' })
  res.end(
    '<iframe style="position:fixed;inset:0;width:100%;height:100%;border:0" sandbox="allow-scripts" src="/index.html"></iframe>',
  )
})
await new Promise((done) => shell.listen(0, '127.0.0.1', done))
try {
  for (let i = 0; i < 100; i++) {
    if (
      await fetch(base + '/healthz')
        .then((r) => r.ok)
        .catch(() => false)
    )
      break
    await sleep(100)
  }
  browser = await chromium.launch({ channel: 'chrome', headless: true })
  const page = await browser.newPage({ viewport: { width: 900, height: 740 } })
  page.on('pageerror', (e) => console.error('Page error', e.message))
  page.on('requestfailed', (req) => console.log('Failed', req.url().slice(0, 90), req.failure()))
  page.on('response', (res) => {
    if (res.url().startsWith(base)) console.log(res.status(), res.url().slice(0, 100))
  })
  page.on('console', (m) => {
    if (m.type() === 'error') console.log(m.text().slice(0, 150))
  })
  await page.goto('http://127.0.0.1:' + shell.address().port + '/')
  const ui = page.frameLocator('iframe')
  await ui
    .getByText('服务在线')
    .waitFor({ timeout: 8000 })
    .catch(async (err) => {
      console.log(
        page.frames().map((f) => f.url()),
        await page.frames()[1]?.locator('body').innerText({ timeout: 2000 }),
      )
      await page.screenshot({ path: '.cache/failure.png' })
      throw err
    })
  await ui
    .locator('#results .row, #results .empty:not(:only-child)')
    .first()
    .waitFor({ timeout: 12000 })
    .catch(() => {})
  console.log(
    'Default view',
    await ui.locator('#count').textContent(),
    (await ui.locator('#results').textContent()).slice(0, 65),
  )
  await page.screenshot({ path: '.cache/desktop.png' })
  await ui.locator('#accounts').click()
  await ui.getByText('微信扫码', { exact: true }).waitFor({ timeout: 5000 })
  assert.equal(await ui.locator('.account-row').count(), 4)
  await page.screenshot({ path: '.cache/accounts.png' })
  await page.setViewportSize({ width: 390, height: 700 })
  assert.ok(await ui.locator('#account-panel').evaluate((el) => el.scrollWidth <= el.clientWidth))
  await ui.locator('#leave-accounts').click()
  await ui.locator('#lx').click()
  await ui.getByText('本机可用 · 5 个平台').waitFor({ timeout: 5000 })
  assert.equal(await ui.locator('#lx-url').inputValue(), base + '/lx/music.js')
  assert.ok(await ui.locator('#lx-panel').evaluate((el) => el.scrollWidth <= el.clientWidth))
  await ui.locator('#lx-providers input').first().uncheck()
  assert.ok(await ui.locator('#lx-download').isDisabled())
  await ui.locator('#lx-fallback').uncheck()
  await ui.locator('#lx-save').click()
  await ui.getByText('本机可用 · 4 个平台').waitFor({ timeout: 5000 })
  await ui.locator('#lx-cancel').click()
  await ui.locator('#lx').click()
  await ui.getByText('本机可用 · 4 个平台').waitFor({ timeout: 5000 })
  assert.ok(!(await ui.locator('#lx-fallback').isChecked()))
  await ui.locator('#lx-download').click()
  await ui.getByText(/已保存到 ~\/Downloads/).waitFor({ timeout: 5000 })
  const [script] = readdirSync(join(root, 'Downloads'))
  const exported = readFileSync(join(root, 'Downloads', script), 'utf8')
  assert.equal(exported, await (await fetch(base + '/lx/music.js')).text())
  assert.ok(!exported.includes('"wy":'))
  await ui.locator('#lx-cancel').click()
  console.log('LX mobile settings and script export passed.')
  await page.setViewportSize({ width: 1060, height: 760 })
  await ui.locator('#source').selectOption('apple')
  await ui.locator('#q').fill('晴天')
  await ui.locator('#search button').click()
  await ui.getByText('搜索结果', { exact: true }).waitFor({ timeout: 3500 })
  await ui.locator('#results .row').first().waitFor({ timeout: 30000 })
  console.log('Apple search', await ui.locator('#count').textContent())
  await page.setViewportSize({ width: 390, height: 700 })
  await page.screenshot({ path: '.cache/mobile.png' })
  const frame = page.frames()[1]
  assert.equal(await frame.evaluate(() => document.documentElement.scrollWidth), 390)
  await ui.locator('audio').evaluate((audio) => (audio.muted = true))
  await ui.getByRole('button', { name: '播放', exact: true }).first().click()
  await frame.waitForFunction(
    () => document.querySelector('audio').currentTime > 0 || document.querySelector('audio').error,
    null,
    { timeout: 25000 },
  )
  console.log('Preview', await ui.locator('audio').evaluate((a) => a.error?.message || a.currentTime))
  assert.ok(await ui.locator('audio').evaluate((a) => a.currentTime > 0))
  await ui.locator('#close').click()
  await ui.locator('#library').click()
  await ui.getByText('下载目录中还没有音频文件。').waitFor()
  await ui.locator('#settings').click()
  await ui.locator('#settings-panel[open]').waitFor()
  await ui.getByText(/仅查看/).waitFor()
  assert.equal(await ui.locator('#download-dir').inputValue(), join(root, 'audio'))
  assert.equal(await ui.locator('#service-port').inputValue(), String(port))
  assert.ok(await ui.locator('#save-settings').isDisabled())
  assert.ok(await ui.locator('#settings-panel').evaluate((el) => el.scrollWidth <= el.clientWidth))
  await ui.locator('#cancel-settings').click()
  console.log('Sandbox iframe loaded. Mobile, search, downloads, settings passed.')
} finally {
  shell.close()
  await browser?.close()
  child.stdin.end()
  await sleep(500)
  assert.notEqual(child.exitCode, null)
}
