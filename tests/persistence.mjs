// Exercise the real macOS Keychain under an isolated, random profile.
// No real user credentials. Never submit the fixtures to provider endpoints.
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { mkdtempSync, readdirSync, rmdirSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'
import { createServer } from 'node:net'
import { chromium } from 'playwright-core'

if (process.platform !== 'darwin') throw Error('This test needs macOS Keychain')
const root = mkdtempSync(join(tmpdir(), 'music-keychain-'))
const binary = resolve(process.argv[2] || '.', 'bin/darwin-' + process.arch + '/music-api')
const server = createServer()
server.listen(0, '127.0.0.1')
await once(server, 'listening')
const port = server.address().port
await new Promise((done) => server.close(done))
const origin = 'http://127.0.0.1:' + port
const browser = await chromium.launch({ channel: 'chrome', headless: true })
let child, page
const row = (s) => page.locator('.account-row').filter({ has: page.locator('.account-icon.' + s) })
const click = (el, name) => el.getByRole('button', { name, exact: true }).click()
async function stop() {
  if (page) {
    await page.close()
    page = undefined
  }
  if (child?.exitCode === null) {
    const closed = once(child, 'close')
    child.stdin.end()
    await closed
  }
}
async function boot() {
  await stop()
  child = spawn(binary, ['-child', '-port', String(port)], {
    cwd: root,
    stdio: ['pipe', 'ignore', 'inherit'],
  })
  for (let i = 0; i < 150; i++) {
    const ready = await fetch(origin + '/healthz')
      .then((r) => r.json())
      .catch(() => null)
    if (ready?.pid === child.pid) break
    if (i === 149) throw Error('Isolated service unavailable')
    await sleep(100)
  }
  page = await browser.newPage({ viewport: { width: 390, height: 720 } })
  page.setDefaultTimeout(9000)
  await page.goto(origin, { waitUntil: 'domcontentloaded' })
  await page.locator('#accounts').click()
  await row('spotify').waitFor()
  assert.equal(await page.locator('.account-row').count(), 6)
}
async function save(s, fields, update = false) {
  await click(row(s), update ? '更新凭据' : '手动登录')
  if (s === 'spotify')
    await page.locator('.manual-mode select').selectOption(fields.refresh_token ? 'refresh' : 'access')
  const inputs = page.locator('.manual-fields input')
  assert.ok(await inputs.evaluateAll((ns) => ns.every((n) => !n.value && n.type === 'password')))
  for (const [k, v] of Object.entries(fields))
    await page.locator('.manual-fields input[name="' + k + '"]').fill(v)
  assert.ok(await page.locator('#account-panel').evaluate((el) => el.scrollWidth <= el.clientWidth + 1))
  await click(page, '保存凭据')
  await row(s)
    .getByText(/已保存/)
    .waitFor()
}
async function grant(s) {
  await click(row(s), '授权 MCP')
  await click(page, '允许读取')
  await row(s).getByText('撤销 MCP', { exact: true }).waitFor()
}
async function logout(s) {
  await click(row(s), s === 'spotify' && process.platform === 'darwin' ? '退出 API' : '退出')
  await click(page, '退出本机账号')
  await row(s).getByText('手动登录', { exact: true }).waitFor()
}
try {
  await boot()
  await save('soda', { credential: 'sessionid=fixture-persist-soda; unused=discard' })
  await save('spotify', { credential: 'fixture-persist-spotify' })
  await grant('spotify')
  await click(row('spotify'), '撤销 MCP')
  await row('spotify').getByText('授权 MCP', { exact: true }).waitFor()
  await grant('spotify')
  await boot()
  for (const s of ['spotify', 'soda']) {
    assert.match(await row(s).innerText(), /已保存/)
    assert.equal(await row(s).getByText('撤销 MCP').count(), 0)
  }
  console.log('Both accounts restored after restart, sharing reset')
  await grant('spotify')
  await save('spotify', { refresh_token: 'fixture-refresh-token', client_id: 'fixture-client' }, true)
  assert.equal(await row('spotify').getByText('撤销 MCP').count(), 0)
  await save('soda', { credential: 'sessionid=fixture-replacement' }, true)
  await grant('soda')
  await boot()
  assert.match(await row('spotify').innerText(), /自动刷新/)
  assert.match(await row('soda').innerText(), /已保存/)
  assert.equal(await page.getByText('撤销 MCP').count(), 0)
  assert.ok(!(await page.content()).includes('fixture-'))
  console.log('Update, refresh mode, no credential echo and second restart passed')
  await logout('spotify')
  await logout('soda')
  await boot()
  for (const s of ['spotify', 'soda'])
    assert.match(await row(s).innerText(), /未登录|Cookie 登录|OAuth 令牌登录/)
  assert.equal(readdirSync(root).length, 0)
  console.log('Logout survived restart. No profile files created.')
} finally {
  if (
    page &&
    !page.isClosed() &&
    child?.pid &&
    child.exitCode === null &&
    (await fetch(origin + '/healthz')
      .then((r) => r.json())
      .then((r) => r.pid === child.pid)
      .catch(() => false))
  ) {
    await page.goto(origin, { waitUntil: 'domcontentloaded' }).catch(() => {})
    await page
      .evaluate(async () => {
        const key = document.body.dataset.client
        if (!key) return
        for (const s of ['spotify', 'soda'])
          await fetch('/api/v1/accounts/' + s + '/logout', {
            method: 'POST',
            headers: { 'X-Music-Client': key },
          })
      })
      .catch(() => {})
  }
  await stop()
  await browser.close()
  if (!readdirSync(root).length) rmdirSync(root)
}
