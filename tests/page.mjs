import { chromium } from 'playwright-core'
import { spawn } from 'node:child_process'
import { tmpdir } from 'node:os'
import { mkdirSync, mkdtempSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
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
  const errors = []
  page.on('pageerror', (e) => {
    console.error(e.message.slice(0, 160))
    errors.push(e.message)
  })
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
  const frame = page.frames()[1]
  await frame
    .waitForFunction(
      () => [...document.querySelectorAll('#results img')].slice(0, 6).every((img) => img.complete),
      null,
      { timeout: 5000 },
    )
    .catch(() => {})
  const checkGlass = async (selector) => {
    const layer = ui.locator(selector).first().locator(':scope > .liquid-layer')
    await layer.locator('canvas').waitFor({ state: 'attached', timeout: 5000 })
    if (await ui.locator('#manage-sources [data-glass-ready]').count())
      await layer
        .locator('..')
        .locator(':scope > [data-glass-ready]')
        .waitFor({ state: 'attached', timeout: 5000 })
  }
  for (const selector of ['nav', '.tools', '#search', '.tabs', '.row-actions'])
    await checkGlass(selector)
  await page.screenshot({ path: '.cache/desktop.png' })
  const checkLayout = async (width) => {
    await page.setViewportSize({ width, height: 700 })
    await frame.waitForFunction((size) => innerWidth === size, width, { timeout: 2500 })
    const overflow = await frame.evaluate(() => {
      // The glass canvas paints a rim outside its host. Check the actual controls
      // in non-scrolling bars and measure scroll width for the page and panels.
      const visible = document.querySelectorAll(
        'html,header,.filters,.player,dialog[open],.list,.directory,.file-tools',
      )
      const outside = [...document.querySelectorAll('.row')].filter((row) => {
        const bounds = row.getBoundingClientRect()
        return [...row.children].some((child) => child.getBoundingClientRect().right > bounds.right + 1)
      })
      return [...visible]
        .filter((n) => {
          if (!n.matches('header,.filters,.player,.file-tools'))
            return n.scrollWidth > n.clientWidth + 1
          const box = n.getBoundingClientRect()
          return [
            ...n.querySelectorAll('button, select, .scrubber, .tools, nav, .tabs, #playing'),
          ].some((control) => {
            const r = control.getBoundingClientRect()
            return r.width > 0 && (r.left < box.left - 1 || r.right > box.right + 1)
          })
        })
        .concat(outside)
        .map(
          (n) => (n.id || n.className || n.tagName) + ' (' + n.scrollWidth + '/' + n.clientWidth + ')',
        )
    })
    assert.deepEqual(overflow, [], 'Overflow at ' + width + 'px: ' + overflow.join(', '))
  }
  for (const width of [320, 375, 390, 425, 426, 540, 541, 700, 701, 806, 941, 1200])
    await checkLayout(width)
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.screenshot({ path: '.cache/dark.png' })
  await page.emulateMedia({ colorScheme: 'light' })
  await page.setViewportSize({ width: 900, height: 740 })
  await checkLayout(375)
  await ui.locator('#source-menu').getByText('网易云', { exact: true }).waitFor({ timeout: 3500 })
  const strip = ui.locator('#source-menu .source-scroller')
  assert.ok(await strip.evaluate((el) => el.scrollWidth <= el.clientWidth + 1))
  await page.screenshot({ path: '.cache/menu-mobile.png' })
  await checkLayout(900)
  await ui.locator('#source-menu').getByText('网易云音乐', { exact: true }).waitFor({ timeout: 3500 })
  await ui.locator('#accounts').click()
  await ui.getByText('微信扫码', { exact: true }).waitFor({ timeout: 5000 })
  assert.equal(await ui.locator('.account-row').count(), 6)
  await checkGlass('.account-actions button')
  await page.screenshot({ path: '.cache/accounts.png' })
  await checkLayout(320)
  await page.setViewportSize({ width: 390, height: 700 })
  assert.ok(await ui.locator('#account-panel').evaluate((el) => el.scrollWidth <= el.clientWidth))
  const spotify = ui.locator('.account-row').filter({ hasText: 'Spotify' })
  if (process.platform === 'darwin') await spotify.getByText('内嵌登录', { exact: true }).waitFor()
  await spotify.getByText('官方 OAuth', { exact: true }).click()
  assert.equal(await ui.locator('#spotify-redirect').inputValue(), base + '/oauth/spotify/callback')
  await checkLayout(320)
  await ui.locator('#spotify-client').fill('invalid')
  await ui.getByRole('button', { name: '登录 Spotify', exact: true }).click()
  await ui.getByText(/请填写应用的 32 位/).waitFor()
  await ui.getByRole('button', { name: '返回账号列表', exact: true }).click()
  await spotify.getByText('手动登录', { exact: true }).click()
  // The fake HOME isolates LX exports and may not have a login keychain.
  // Real writes and restart tests run with a random profile in persistence.mjs.
  await ui.locator('.session-value').fill('invalid')
  await ui.getByText('保存凭据', { exact: true }).click()
  await ui.getByText(/凭据格式无效/).waitFor()
  await ui.locator('.manual-mode select').selectOption('refresh')
  assert.equal(await ui.locator('.manual-fields input[type=password]').count(), 3)
  await checkLayout(320)
  await ui.locator('#account-body').getByText('取消', { exact: true }).click()
  await spotify.getByText('手动登录', { exact: true }).waitFor()
  await ui.locator('#leave-accounts').click()
  await ui.locator('#lx').click()
  await ui.getByText('本机可用 · 5 个平台').waitFor({ timeout: 5000 })
  assert.equal(await ui.locator('#lx-url').inputValue(), base + '/lx/music.js')
  await page.screenshot({ path: '.cache/lx-web.png' })
  await checkLayout(320)
  assert.ok(
    await ui.locator('#lx-panel').evaluate((panel) => {
      const save = panel.querySelector('#lx-save').getBoundingClientRect()
      const bounds = panel.getBoundingClientRect()
      return save.bottom <= bounds.bottom && save.top >= bounds.top
    }),
  )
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
  const menu = ui.locator('#source-menu')
  const tabs = menu.getByRole('radio')
  const manage = ui.locator('#manage-sources button')
  const choices = ui.locator('#source-choices input')
  const apply = ui.locator('#source-save')
  await menu.getByText('网易云音乐', { exact: true }).waitFor({ timeout: 4000 })
  assert.deepEqual(await tabs.allTextContents(), ['网易云音乐', '酷我音乐', '咪咕音乐'])
  assert.equal(await tabs.first().getAttribute('aria-checked'), 'true')
  await tabs.first().press('ArrowRight')
  await menu.locator('[aria-checked=true]').filter({ hasText: '酷我音乐' }).waitFor({ timeout: 2500 })
  await manage.click()
  assert.equal(await choices.count(), 13)
  await checkLayout(320)
  for (const input of await choices.all()) await input.uncheck()
  assert.ok(await apply.isDisabled())
  await page.screenshot({ path: '.cache/source-picker.png' })
  await ui.locator('#source-cancel').click()
  assert.equal(await tabs.count(), 3)
  await manage.click()
  for (const input of await choices.all()) await input.check()
  await apply.click()
  await tabs.nth(12).waitFor()
  assert.equal(await tabs.count(), 13)
  assert.ok(
    await strip.evaluate((el) => {
      const style = getComputedStyle(el)
      return (
        style.overflowY === 'hidden' &&
        style.scrollbarWidth === 'none' &&
        el.scrollWidth > el.clientWidth &&
        el.offsetHeight === el.clientHeight &&
        el.offsetWidth === el.clientWidth
      )
    }),
  )
  await tabs.last().click()
  assert.equal(await tabs.last().getAttribute('aria-checked'), 'true')
  assert.ok(await strip.evaluate((el) => el.scrollLeft > 0))
  await checkLayout(320)
  await manage.click()
  await ui.locator('#source-defaults').click()
  await apply.click()
  await menu.getByRole('radio', { name: '网易云音乐', checked: true }).waitFor()
  assert.equal(await tabs.count(), 3)
  await checkLayout(1060)
  await menu.getByText('网易云音乐', { exact: true }).waitFor({ timeout: 4000 })
  await page.screenshot({ path: '.cache/menu-restored.png' })
  await manage.click()
  for (const input of await choices.all()) await input.uncheck()
  await ui.locator('#source-choices input[value=apple]').check()
  await apply.click()
  await menu.getByRole('radio', { name: 'Apple Music', checked: true }).waitFor()
  assert.equal(await tabs.count(), 1)
  assert.deepEqual(JSON.parse(readFileSync(join(root, 'sources.json'), 'utf8')), ['apple'])
  assert.deepEqual((await (await fetch(base + '/api/v1/platforms')).json()).data.enabled_sources, [
    'apple',
  ])
  await page.screenshot({ path: '.cache/single-source.png' })
  console.log('Source menu, keyboard, cancellation, persistence, and 1–13 providers passed.')
  await ui.locator('#q').fill('晴天')
  await ui.locator('#search button').click()
  await ui.getByText('搜索结果', { exact: true }).waitFor({ timeout: 3500 })
  await ui.locator('#results .row').first().waitFor({ timeout: 30000 })
  console.log('Apple search', await ui.locator('#count').textContent())
  await page.setViewportSize({ width: 390, height: 700 })
  await page.screenshot({ path: '.cache/mobile.png' })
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
  await ui.locator('#pause').click()
  assert.ok(await ui.locator('audio').evaluate((a) => a.paused))
  assert.ok(await ui.locator('#prev').isDisabled())
  assert.ok(await ui.locator('#next').isEnabled())
  const position = await ui.locator('audio').evaluate((a) => a.currentTime)
  const seek = ui.getByRole('slider', { name: '播放进度' })
  await seek.press('ArrowRight')
  await frame.waitForFunction(
    (before) => document.querySelector('audio').currentTime > before,
    position,
    { timeout: 4000 },
  )
  await checkGlass('.player')
  await checkGlass('#pause')
  await page.screenshot({ path: '.cache/player.png' })
  await checkLayout(1100)
  const volume = ui.getByRole('slider', { name: '音量' })
  await volume.press('ArrowRight')
  assert.equal(await ui.locator('audio').evaluate((a) => a.volume), 0.01)
  await ui.locator('audio').evaluate((a) => {
    a.muted = true
  })
  await checkLayout(390)
  await checkLayout(320)
  await ui.locator('#next').click()
  assert.equal(
    await ui.locator('#playing strong').textContent(),
    await ui.locator('.row .info button').nth(1).textContent(),
  )
  await ui.locator('#prev').click()
  assert.ok(await ui.locator('#prev').isDisabled())
  await ui.locator('#close').click()
  assert.ok(await ui.locator('footer').isHidden())
  await ui.locator('#library').click()
  await ui.getByText('下载目录中还没有音频文件。').waitFor()
  assert.ok(await ui.locator('#browse').isHidden())
  await ui
    .locator('#folder')
    .filter({ hasText: join(root, 'audio') })
    .waitFor({ timeout: 5000 })
  mkdirSync(join(root, 'audio'), { recursive: true })
  for (const file of ['Song 01.mp3', 'Long name '.repeat(10) + '.flac'])
    writeFileSync(join(root, 'audio', file), 'test')
  await ui.locator('#refresh').click()
  await ui.locator('.row.file').nth(1).waitFor()
  await checkLayout(320)
  await ui.locator('#find-file').fill('SONG')
  assert.equal(await ui.locator('.row.file').count(), 1)
  await ui.locator('#find-file').fill('missing')
  await ui.getByText('没有匹配的文件。').waitFor()
  await ui.locator('#find-file').fill('')
  await checkLayout(900)
  await page.screenshot({ path: '.cache/library-web.png' })
  await ui.locator('#edit-folder').click()
  await ui.locator('#settings-panel[open]').waitFor()
  await ui.getByText(/仅查看/).waitFor()
  assert.equal(await ui.locator('#download-dir').inputValue(), join(root, 'audio'))
  assert.equal(await ui.locator('#service-port').inputValue(), String(port))
  assert.ok(await ui.locator('#save-settings').isDisabled())
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.screenshot({ path: '.cache/settings-dark.png' })
  await checkLayout(320)
  assert.ok(await ui.locator('#settings-panel').evaluate((el) => el.scrollWidth <= el.clientWidth))
  await ui.locator('#cancel-settings').click()
  await ui.locator('#discover').click()
  await ui.getByText('搜索结果', { exact: true }).waitFor()
  assert.equal(await ui.locator('#q').inputValue(), '晴天')
  await manage.click()
  await ui.locator('#source-defaults').click()
  await apply.click()
  await menu.getByRole('radio', { name: '网易云音乐' }).click()
  await ui.locator('#categories').click()
  await ui.locator('.category-tags button').first().waitFor({ timeout: 30000 })
  await checkLayout(320)
  await ui.locator('#category-filter').fill('华语')
  await ui.locator('.category-tags button').filter({ hasText: '华语' }).first().click()
  await ui.locator('.collection').first().waitFor({ timeout: 30000 })
  const firstCategoryItem = await ui.locator('.collection .info button').first().textContent()
  await ui.locator('#playlist-pages').getByText('下一页').click()
  await ui.getByText('第 2 页', { exact: true }).waitFor({ timeout: 30000 })
  await ui.locator('#playlist-pages').getByText('上一页').click()
  await ui.getByText('第 1 页', { exact: true }).waitFor()
  assert.equal(await ui.locator('.collection .info button').first().textContent(), firstCategoryItem)
  await ui.locator('#catalog').click()
  await ui.getByText('13 个平台 · 14 项能力').waitFor()
  assert.equal(await ui.locator('.matrix tbody td').count(), 182)
  assert.equal(await ui.locator('.matrix .unstable').count(), 2)
  assert.equal(await ui.locator('.matrix .preview').count(), 2)
  for (const width of [320, 390, 800, 1280]) {
    await checkLayout(width)
    assert.ok(
      await ui
        .locator('.matrix thead th')
        .evaluateAll((cells) => cells.every((cell) => getComputedStyle(cell).whiteSpace === 'nowrap')),
    )
    if (width === 390) {
      await ui.locator('.matrix').evaluate((el) => (el.scrollLeft = 400))
      assert.ok(
        await ui
          .locator('.matrix')
          .evaluate(
            (el) =>
              el.scrollLeft > 0 &&
              Math.abs(
                el.querySelector('th').getBoundingClientRect().x - el.getBoundingClientRect().x,
              ) < 3,
          ),
      )
      await ui.locator('.matrix').screenshot({ path: '.cache/cap-mobile.png' })
      await ui.locator('.matrix').evaluate((el) => (el.scrollLeft = 0))
    }
  }
  await page.emulateMedia({ colorScheme: 'light' })
  await page.setViewportSize({ width: 1280, height: 1290 })
  await frame.waitForFunction(() => innerHeight === 1290)
  await ui.locator('#platforms').screenshot({ path: '.cache/platforms.png' })
  for (const [id, count] of [
    ['user_playlists', 5],
    ['qr_login', 4],
    ['playlist_categories', 10],
  ]) {
    await ui.locator('#feature-filter').selectOption(id)
    assert.equal(await ui.locator('.matrix tbody tr').count(), count)
  }
  await ui.locator('#feature-filter').selectOption('recommend')
  assert.equal(await ui.locator('.matrix tbody tr').count(), 5)
  await ui.locator('#platform-filter').fill('netease')
  assert.equal(await ui.locator('.matrix tbody tr').count(), 1)
  await ui.locator('.matrix tbody button').click()
  await ui.locator('#quality-options button').first().waitFor({ timeout: 8000 })
  await checkLayout(320)
  await ui.locator('#source-tools').getByText('推荐歌单').click()
  await ui.locator('#results .collection').first().waitFor({ timeout: 35000 })
  await ui.locator('#results .collection .info button').first().click()
  await ui.locator('#results .listen').first().waitFor({ timeout: 35000 })
  await ui.locator('#back').click()
  await ui.locator('#results .collection').first().waitFor({ timeout: 35000 })
  await checkLayout(900)
  for (const [type, id, title] of [
    ['song', '2668397359', '单曲'],
    ['playlist', '14343682292', '歌单'],
    ['album', '401726937', '专辑'],
  ]) {
    await ui.locator('#q').fill('https://music.163.com/#/' + type + '?id=' + id)
    await ui.getByRole('button', { name: '解析', exact: true }).click()
    await ui
      .locator('#title')
      .filter({ hasText: '网易云音乐 · ' + title })
      .waitFor({ timeout: 35000 })
    await ui.locator('#results .listen').first().waitFor()
    console.log(type, await ui.locator('#count').textContent())
  }
  assert.deepEqual(errors, [])
  console.log('Sandbox iframe loaded. Mobile, search, downloads, settings passed.')
} finally {
  shell.close()
  await browser?.close()
  child.stdin.end()
  await sleep(500)
  assert.notEqual(child.exitCode, null)
}
