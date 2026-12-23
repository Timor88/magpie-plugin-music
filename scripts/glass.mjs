import { build } from 'esbuild'
import { createHash } from 'node:crypto'
import { execFileSync } from 'node:child_process'
import { writeFileSync, mkdirSync } from 'node:fs'
import { resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

// Serve all controls from the plugin itself. No runtime CDN or remote styles.
const options = { bundle: true, jsx: 'automatic', target: 'es2022', tsconfig: 'ui/tsconfig.json' }
await build({
  ...options,
  entryPoints: ['ui/controls.tsx'],
  minify: true,
  legalComments: 'inline',
  outfile: 'web/glass.js',
})
execFileSync(
  process.execPath,
  [
    'node_modules/@tailwindcss/cli/dist/index.mjs',
    '-i',
    'ui/glass.css',
    '-o',
    'web/glass.css',
    '--minify',
  ],
  { stdio: 'inherit' },
)

// React hoists the kit's single inline stylesheet. Allow only its exact hash.
mkdirSync('.cache', { recursive: true })
const modulePath = resolve('.cache/glass-styles.mjs')
await build({
  ...options,
  entryPoints: ['ui/components/liquid-glass/glass-layer.tsx'],
  platform: 'node',
  format: 'esm',
  packages: 'external',
  outfile: modulePath,
})
const { GLASS_CSS } = await import(pathToFileURL(modulePath))
writeFileSync('web/glass.csp', createHash('sha256').update(GLASS_CSS).digest('base64'))
