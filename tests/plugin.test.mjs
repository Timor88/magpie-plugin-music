import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import plugin from '../dist/plugin.js'

test('installation includes the page, icon and a valid loopback service setting', () => {
  const pkg = JSON.parse(readFileSync('package.json'))
  const { page, options } = pkg.magpie
  assert.equal(page.service.port, options[page.service.option])
  assert.match(readFileSync(page.file, 'utf8'), /_magpie\/bridge.js/)
  assert.match(readFileSync(page.icon, 'utf8'), /<svg/)
  assert.equal(typeof plugin.server, 'function')
})
test('invalid options cannot start a child process', () => {
  for (const port of [-1, 0, 0.5, 65536, 'abc']) {
    assert.throws(() => plugin.server({}, { port }), /端口/)
  }
  assert.throws(() => plugin.server({}, { downloadDir: '../outside' }), /绝对路径/)
})
