import './glass.mjs'
import { build } from 'esbuild'
import { execFileSync } from 'node:child_process'
import { mkdirSync } from 'node:fs'
import { resolve } from 'node:path'
const bin = process.platform === 'win32' ? 'music-api.exe' : 'music-api'
const folder = 'bin/' + process.platform + '-' + process.arch
mkdirSync(folder, { recursive: true })
if (process.platform === 'darwin') {
  const arch = process.arch === 'arm64' ? 'arm64' : 'x86_64'
  execFileSync(
    'swiftc',
    [
      '-target',
      arch + '-apple-macosx14.0',
      '-module-cache-path',
      resolve('.cache/swift'),
      '-O',
      'scripts/SpotifyWeb.swift',
      '-o',
      folder + '/SpotifyWeb',
    ],
    { stdio: 'inherit' },
  )
}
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
