import { execFileSync } from 'node:child_process'
import { mkdirSync, readFileSync, copyFileSync } from 'node:fs'
const { name, version } = JSON.parse(readFileSync('package.json'))
const folder = 'release/music'
const archive = name + '-' + version + '.tgz'
mkdirSync(folder, { recursive: true })
execFileSync('tar', ['-xzf', archive, '--strip-components=1', '-C', folder])
copyFileSync('package-lock.json', folder + '/package-lock.json')
console.log('Magpie plugin folder:', folder)
