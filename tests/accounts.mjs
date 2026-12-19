// Live smoke test. Never print, save, or transmit the QR image or local login handle.
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { tmpdir } from 'node:os'
import { mkdtempSync, existsSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { createServer } from 'node:net'
import { setTimeout as sleep } from 'node:timers/promises'
import { chromium } from 'playwright-core'

const dir = mkdtempSync(join(tmpdir(), 'music-scan-'))
const free = createServer()
await new Promise((done) => free.listen(0, '127.0.0.1', done))
const { port } = free.address()
await new Promise((done) => free.close(done))
const origin = 'http://127.0.0.1:' + port
const proc = spawn(
  resolve('bin/' + process.platform + '-' + process.arch + '/music-api'),
  ['-port', String(port), '-child'],
  { cwd: dir, stdio: ['pipe', 'ignore', 'inherit'] },
)
let browser
try {
  for (let i = 0; i < 100; i++) {
    if (
      await fetch(origin + '/healthz')
        .then((r) => r.ok)
        .catch(() => false)
    )
      break
    await sleep(100)
  }
  browser = await chromium.launch({ channel: 'chrome', headless: true })
  const failures = []
  async function exercise(method) {
    const source = method === 'qq_wx' ? 'qq' : method
    const page = await browser.newPage({ viewport: { width: 800, height: 700 } })
    try {
      await page.goto(origin)
      await page.locator('#accounts').click()
      await page.locator('.account-row').first().waitFor({ timeout: 8000 })
      const button = page
        .locator('.account-row')
        .filter({ has: page.locator('.account-icon.' + source) })
        .getByRole('button', {
          name: method === 'qq' ? 'QQ 扫码' : method === 'qq_wx' ? '微信扫码' : '扫码登录',
          exact: true,
        })
      await button.click()
      await page.locator('.qr-image img, .qr-image span').waitFor({ timeout: 45000 })
      const width = await page.locator('.qr-image').evaluate(
        (el) =>
          el
            .querySelector('img')
            ?.decode()
            .then(() => el.querySelector('img').naturalWidth) || 0,
      )
      if (!width) throw Error(await page.locator('.qr-box strong').textContent())
      const poll = await page.waitForResponse(
        (res) => res.url().endsWith('/poll') && res.request().method() === 'POST',
        { timeout: 53000 },
      )
      const reply = await poll.json()
      assert.deepEqual(reply.data, { status: 'waiting' })
      const closed = page.waitForResponse(
        (res) => res.url().endsWith('/cancel') && res.request().method() === 'POST',
      )
      await page.getByText('返回账号列表').click()
      assert.equal((await closed).status(), 200)
      console.log(method, 'image width', width, 'waiting + cancel OK')
    } catch (e) {
      console.log(method, e.message.slice(0, 130))
      failures.push(method)
    } finally {
      await page.close()
    }
  }
  // QQ and WeChat share one session slot.
  await Promise.all(
    ['netease', 'kugou', 'bilibili'].map(exercise).concat(exercise('qq').then(() => exercise('qq_wx'))),
  )
  assert.equal(existsSync(join(dir, 'cookies.json')), false)
  assert.deepEqual(failures, [])
} finally {
  await browser?.close()
  proc.stdin.end()
  await sleep(500)
}
