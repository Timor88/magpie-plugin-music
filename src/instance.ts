import { randomBytes } from 'node:crypto'
import { spawn, type ChildProcess } from 'node:child_process'
import { mkdirSync, existsSync } from 'node:fs'
import { homedir } from 'node:os'
import { join, isAbsolute } from 'node:path'
import { fileURLToPath } from 'node:url'
import { setTimeout as sleep } from 'node:timers/promises'

export type Options = { port?: number | string; downloadDir?: string; quality?: string }

export function start(directory: string, options: Options) {
  const port = Number(options.port ?? 1201)
  if (!Number.isInteger(port) || port < 1 || port > 65535) throw Error('端口必须是 1 到 65535 的整数')
  const origin = 'http://127.0.0.1:' + port
  const name = process.platform === 'win32' ? 'music-api.exe' : 'music-api'
  const executable = fileURLToPath(
    new URL('../bin/' + process.platform + '-' + process.arch + '/' + name, import.meta.url),
  )
  if (!existsSync(executable)) throw Error('缺少本机音乐服务程序，请先运行 npm run build')
  const downloads =
    options.downloadDir?.trim().replace(/^~\//, homedir() + '/') || join(homedir(), 'Music', 'Magpie')
  if (!isAbsolute(downloads)) throw Error('downloadDir 需要绝对路径')
  const cwd = join(directory, 'music')
  mkdirSync(cwd, { recursive: true, mode: 0o700 })
  // A direct binary or a standalone test host must not modify another Magpie profile.
  const configHome = process.env.XDG_CONFIG_HOME || join(homedir(), '.config')
  const pluginArgs =
    directory === join(configHome, 'magpie') && existsSync(join(directory, 'plugins.json'))
      ? ['-plugin', fileURLToPath(new URL('../', import.meta.url)).replace(/[/\\]$/, '')]
      : []
  const mcpKey = randomBytes(32).toString('hex')
  const quality = options.quality || 'auto'
  let child: ChildProcess | undefined
  let tries = 0
  let last = ''
  let pending: NodeJS.Timeout | undefined

  function run() {
    if (child) return
    if (pending) clearTimeout(pending)
    const since = Date.now()
    const proc = spawn(
      executable,
      [
        '-child',
        '-mcp-stdin',
        '-port',
        String(port),
        '-downloads',
        downloads,
        '-quality',
        quality,
        ...pluginArgs,
      ],
      { cwd, stdio: ['pipe', 'ignore', 'pipe'], windowsHide: true },
    )
    child = proc
    proc.stdin.on('error', () => {
      /* A failed launch closes the pipe. */
    })
    proc.stdin.write(mcpKey)
    proc.stderr?.on('data', (chunk) => {
      last = String(chunk).trim().slice(-320)
      console.error('[music]', last)
    })
    proc.on('error', (err) => {
      last = err.message
    })
    proc.once('close', () => {
      child = undefined
      tries = Date.now() - since > 60000 ? 1 : tries + 1
      if (tries < 5) pending = setTimeout(run, 250 * 2 ** tries).unref()
    })
  }
  // A short CLI invocation shouldn't start another server.
  pending = setTimeout(run, 500).unref()
  process.once('exit', () => child?.kill())
  async function ready(signal: AbortSignal) {
    if (!child) {
      if (tries >= 5) tries = 0
      run()
    }
    const until = Date.now() + 9000
    while (Date.now() < until && tries < 5) {
      signal.throwIfAborted()
      try {
        const res = await fetch(origin + '/healthz', {
          redirect: 'error',
          signal: AbortSignal.any([signal, AbortSignal.timeout(600)]),
        })
        const data = await res.json()
        if (child?.pid && data.service === 'magpie-plugin-music' && data.pid === child.pid) return
      } catch {
        /* Wait while the previous host releases the port. */
      }
      await sleep(150, undefined, { signal })
    }
    throw Error('音乐服务未就绪，请检查端口 ' + port + ' 或插件日志。' + last)
  }
  return { origin, ready, quality, mcpKey }
}
