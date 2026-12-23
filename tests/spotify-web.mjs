// Build only the isolated test binary with WEB_TEST. Production has fixed HTTPS origins.
import { spawn, execFileSync } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import { createServer } from 'node:http'
import { once } from 'node:events'
import { createInterface } from 'node:readline'
import assert from 'node:assert/strict'
import { mkdirSync } from 'node:fs'
mkdirSync('.cache', { recursive: true })
const executable = '.cache/SpotifyWebTest'
execFileSync(
  'swiftc',
  [
    '-target',
    (process.arch === 'arm64' ? 'arm64' : 'x86_64') + '-apple-macosx14.0',
    '-module-cache-path',
    '.cache/swift',
    '-D',
    'WEB_TEST',
    'scripts/SpotifyWeb.swift',
    '-o',
    executable,
  ],
  { stdio: 'inherit' },
)
let allow = true,
  rotation = 0,
  revoked = false
const server = createServer((req, res) => {
  const valid = !revoked && rotation > 0 && req.headers.cookie === 'fixture=' + rotation
  res.setHeader('Content-Type', 'text/html')
  res.setHeader('Cache-Control', 'no-store')
  if (req.url === '/') {
    if (allow) {
      allow = false
      res.setHeader('Set-Cookie', 'fixture=' + ++rotation + '; Path=/; HttpOnly; Max-Age=3600')
      res.writeHead(302, { Location: '/en/status' })
    } else res.writeHead(302, { Location: '/en/login' })
  } else if (req.url === '/en/status') {
    if (valid) res.setHeader('Set-Cookie', 'fixture=' + ++rotation + '; Path=/; HttpOnly; Max-Age=3600')
    res.end(valid ? '<button>Log out</button>' : '<p>You are logged out.</p>')
    return
  } else if (req.url === '/en/login') return res.end('<input id="username">')
  res.end('<p>Fixture</p>')
})
server.listen(0, '127.0.0.1')
await once(server, 'listening')
const id = randomUUID()
function launch() {
  const proc = spawn(executable, [id, String(server.address().port)], {
    stdio: ['pipe', 'pipe', 'inherit'],
  })
  const lines = createInterface({ input: proc.stdout })[Symbol.asyncIterator]()
  return {
    async expect(command, expected) {
      if (command) proc.stdin.write(command + '\n')
      let timer
      try {
        const { value } = await Promise.race([
          lines.next(),
          new Promise((_, reject) => {
            timer = setTimeout(() => reject(Error('timeout ' + expected)), 15000)
          }),
        ])
        assert.equal(value, expected)
        console.log('WebKit', expected)
      } finally {
        clearTimeout(timer)
      }
    },
    async end() {
      const exited = once(proc, 'exit')
      proc.stdin.end()
      if (proc.exitCode === null) await exited
    },
  }
}
let app = launch()
try {
  await app.expect('show', 'verified')
  await app.expect(null, 'library')
  await app.expect(null, 'verified')
  assert.ok(rotation >= 3)
  await app.end()
  app = launch()
  await app.expect('check', 'verified')
  revoked = true
  await app.expect(null, 'expired')
  revoked = false
  await app.expect('clear', 'cleared')
  await app.end()
  app = launch()
  await app.expect('check', 'expired')
  await app.expect('show', 'form')
  await app.expect('clear', 'cleared')
  console.log('Isolated profile, automatic renewal, restart, expiry and deletion passed')
} finally {
  await app.end()
  server.close()
}
