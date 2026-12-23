import { spawn } from 'node:child_process'
import { mkdtempSync, readdirSync, statSync } from 'node:fs'
import { tmpdir, homedir } from 'node:os'
import { join, resolve } from 'node:path'
import { createInterface } from 'node:readline'
import assert from 'node:assert/strict'
import { setTimeout as sleep } from 'node:timers/promises'
import { createServer } from 'node:net'
const cache = join(homedir(), '.cache/magpie')
function newest(dir, match) {
  return readdirSync(dir)
    .filter((n) => match.test(n))
    .map((n) => join(dir, n))
    .sort((a, b) => statSync(b).mtimeMs - statSync(a).mtimeMs)[0]
}
const bun = process.env.MAGPIE_BUN || join(newest(join(cache, 'bun'), /^\d+\./), 'magpie-bun')
const host = process.env.MAGPIE_HOST || newest(join(cache, 'plugin-host'), /^host-.*\.js$/)
const root = mkdtempSync(join(tmpdir(), 'music-host-'))
const spec = 'magpie-plugin-music'
const free = createServer()
await new Promise((resolve) => free.listen(0, '127.0.0.1', resolve))
const { port } = free.address()
await new Promise((resolve) => free.close(resolve))
const endpoint = 'http://127.0.0.1:' + port
const proc = spawn(bun, [host], { cwd: root, stdio: ['pipe', 'pipe', 'inherit'] })
const calls = new Map()
let count = 0
createInterface({ input: proc.stdout }).on('line', (line) => {
  const msg = JSON.parse(line)
  if (msg.id) calls.get(msg.id)?.(msg)
})
function call(method, params) {
  const id = ++count
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(Error('Host timeout ' + method)), 60000)
    calls.set(id, (msg) => {
      clearTimeout(timer)
      calls.delete(id)
      msg.error ? reject(Error(msg.error.message)) : resolve(msg.result)
    })
    proc.stdin.write(JSON.stringify({ method, params, id }) + '\n')
  })
}
try {
  const init = await call('init', {
    directory: root,
    authPath: join(root, 'auth.json'),
    plugins: [
      {
        spec,
        target: resolve(process.argv[2] || '.'),
        path: true,
        options: { port, downloadDir: join(root, 'audio') },
      },
    ],
  })
  const p = init.plugins[0]
  assert.ok(!p.error, p.error)
  console.log(
    'Magpie tools',
    p.tools?.map((t) => t.name),
  )
  assert.equal(p.tools.length, 18)
  for (const name of [
    'resolve',
    'recommend',
    'downloads',
    'playlist_categories',
    'category_playlists',
    'user_playlists',
    'qr_login',
  ])
    assert.ok(p.tools.some((t) => t.name === name))
  assert.ok(p.tools.find((t) => t.name === 'search').schema.properties.q)
  const tool = (name, args) => call('tool', { spec, name, args })
  const result = await tool('platforms', {})
  assert.match(JSON.stringify(result), /netease/)
  const catalog = JSON.parse(
    Object.values(result).find((v) => typeof v === 'string' && v.includes('enabled_sources')),
  )
  assert.deepEqual(catalog.enabled_sources, ['netease', 'kuwo', 'migu'])
  const filtered = await tool('platforms', { feature: 'recommend' })
  assert.doesNotMatch(JSON.stringify(filtered), /"id":"apple"/)
  assert.match(JSON.stringify(filtered), /spotify/)
  await assert.rejects(tool('resolve', { q: 'https://example.org/album/123' }))
  await assert.rejects(tool('recommend', { sources: ['apple'] }))
  assert.match(JSON.stringify(await tool('downloads', {})), /total/)
  await assert.rejects(tool('user_playlists', { source: 'qq' }), /未授权/)
  await assert.rejects(tool('playlist', { source: 'qq', id: 'profile:favorites' }), /未授权/)
  await assert.rejects(tool('category_playlists', { source: 'qq', category: '1', page: 0 }))
  assert.match(JSON.stringify(await tool('qr_login', { method: 'qq_wx' })), /#login\\?\/qq_wx/)
  const quality = await tool('qualities', { source: 'qq' })
  assert.match(JSON.stringify(quality), /qualities/)
  await assert.rejects(tool('search', { q: '' }))
  console.log('Host RPC, schemas, input validation and Go child passed')
  if (process.env.MUSIC_LIVE) {
    for (const source of ['netease', 'qq', 'apple']) {
      try {
        const results = await tool('search', { q: '晴天', sources: [source], limit: 2 })
        console.log(source, JSON.stringify(results).slice(0, 360))
      } catch (e) {
        console.log(source, e.message)
      }
    }
  }
} finally {
  proc.kill('SIGTERM')
  await sleep(600)
  const alive = await fetch(endpoint + '/healthz', { signal: AbortSignal.timeout(1200) }).catch(
    () => null,
  )
  assert.equal(alive, null, 'music child still running')
  console.log('Host stopped. Child released its port.')
}
