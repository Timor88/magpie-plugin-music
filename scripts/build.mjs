import { build } from 'esbuild'
import { execFileSync } from 'node:child_process'
import { mkdirSync } from 'node:fs'
import { resolve } from 'node:path'
const bin = process.platform === 'win32' ? 'music-api.exe' : 'music-api'
const folder = 'bin/' + process.platform + '-' + process.arch
mkdirSync(folder, { recursive: true })
execFileSync('go', ['build', '-trimpath', '-ldflags=-s -w', '-o', folder + '/' + bin, '.'], {
  stdio: 'inherit',
  env: {
    ...process.env,
    CGO_ENABLED: process.platform === 'darwin' ? '1' : '0',
    GOCACHE: process.env.GOCACHE || resolve('.cache/go'),
  },
})
await build({
  entryPoints: ['src/plugin.ts'],
  platform: 'node',
  format: 'esm',
  target: 'node22',
  bundle: true,
  outfile: 'dist/plugin.js',
})
