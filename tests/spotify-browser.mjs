// Launched only by TestSpotifyBrowserKeychain. No real Spotify traffic.
import { chromium } from 'playwright-core'
import { createInterface } from 'node:readline'
import assert from 'node:assert/strict'

const origin = process.argv[2]
const links = createInterface({ input: process.stdin })
const launches = links[Symbol.asyncIterator]()
const browser = await chromium.launch({ channel: 'chrome', headless: true })
try {
  const page = await browser.newPage({ viewport: { width: 900, height: 740 } })
  const auth = await browser.newPage()
  const errors = []
  page.on('pageerror', (err) => errors.push(err.message))
  page.setDefaultTimeout(8000)
  await page.route('**/api/v1/ranking/hot*', (route) =>
    route.fulfill({ json: { code: 200, data: [] } }),
  )
  await page.goto(origin)
  await page.locator('#accounts').click()
  const row = page.locator('.account-row').filter({ has: page.locator('.account-icon.spotify') })
  const button = (name) => page.getByRole('button', { name, exact: true })
  await row.getByText('官方 OAuth', { exact: true }).click()
  assert.equal(await page.locator('#spotify-redirect').inputValue(), origin + '/oauth/spotify/callback')
  await button('登录 Spotify').click()
  await page.getByText(/请填写应用的 32 位/).waitFor()
  await page.setViewportSize({ width: 320, height: 700 })
  assert.ok(await page.locator('#account-panel').evaluate((el) => el.scrollWidth <= el.clientWidth + 1))
  await page.setViewportSize({ width: 900, height: 740 })
  await page.locator('#spotify-client').fill('0123456789abcdef0123456789abcdef')
  await button('登录 Spotify').click()
  const { value } = await launches.next()
  assert.ok(value.startsWith(origin + '/oauth/spotify/launch/'))
  const redirect = await fetch(value, { redirect: 'manual' })
  const target = new URL(redirect.headers.get('location'))
  assert.equal(target.origin, 'https://accounts.spotify.com')
  assert.equal(target.pathname, '/authorize')
  assert.equal(target.searchParams.get('code_challenge_method'), 'S256')
  assert.equal(target.searchParams.get('scope'), 'playlist-read-private')
  assert.equal(target.searchParams.get('redirect_uri'), origin + '/oauth/spotify/callback')
  const back = new URL(target.searchParams.get('redirect_uri'))
  back.searchParams.set('state', target.searchParams.get('state'))
  back.searchParams.set('code', 'fixture-browser-code')
  await auth.route('**/*', (route) => {
    const url = new URL(route.request().url())
    if (url.origin === origin) return route.continue()
    if (url.href === target.href)
      return route.fulfill({ status: 302, headers: { Location: back.href } })
    return route.abort()
  })
  await auth.goto(target.href)
  assert.equal(auth.url(), origin + '/oauth/spotify/result/saved')
  await auth.getByText(/Spotify 授权成功/).waitFor()
  await row.getByText(/已保存.*自动刷新/).waitFor()
  await row.getByText('检测', { exact: true }).click()
  await row.getByText(/登录有效.*自动刷新/).waitFor()
  await row.getByText('授权 MCP', { exact: true }).waitFor()
  await row.getByText('重新授权', { exact: true }).click()
  assert.equal(await page.locator('#spotify-client').inputValue(), '0123456789abcdef0123456789abcdef')
  await button('登录 Spotify').click()
  const again = await launches.next()
  const resp = await fetch(again.value, { redirect: 'manual' })
  const next = new URL(resp.headers.get('location'))
  await button('取消授权').click()
  await row.getByText('重新授权', { exact: true }).waitFor()
  back.searchParams.set('state', next.searchParams.get('state'))
  await auth.goto(back.href)
  assert.equal(auth.url(), origin + '/oauth/spotify/result/invalid')
  assert.deepEqual(errors, [])
  console.log(
    'Browser/loopback: PKCE, callback, Keychain write, refresh rotation, account check, cancel and stale callback passed (fixture provider).',
  )
} finally {
  links.close()
  process.stdin.unref()
  await browser.close()
}
