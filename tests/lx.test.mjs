import test from 'node:test'
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import assert from 'node:assert/strict'

test('LX adapter handles legacy and current metadata for five sources', async () => {
  const base = 'http://127.0.0.1:1201'
  let handler, metadata, params
  const lx = {
    EVENT_NAMES: { inited: 'init', request: 'request' },
    on(name, fn) {
      handler = fn
    },
    send(name, data) {
      metadata = data
    },
    request(url, opts, done) {
      params = new URL(url).searchParams
      assert.equal(opts.headers['X-Music-LX'], '1')
      done(null, { body: JSON.stringify({ code: 200, data: { url: base + '/lx/v1/stream/local' } }) })
    },
  }
  const js = readFileSync('lx/music.js', 'utf8')
    .replace('__LX_BASE__', base)
    .replace('__LX_SOURCES__', JSON.stringify({ wy: {}, tx: {}, kg: {}, kw: {}, mg: {} }))
  runInNewContext(js, { lx })
  assert.equal(Object.keys(metadata.sources).length, 5)
  const hash = 'B'.repeat(32)
  for (const [source, musicInfo, id] of [
    ['wy', { songmid: 123 }, '123'],
    ['tx', { meta: { songId: '00mid' } }, '00mid'],
    ['kw', { songmid: 'MUSIC_143' }, '143'],
    ['mg', { songname: '测试', copyrightId: '789' }, '789'],
    ['kg', { hash, _qualitys: { '128k': { hash } } }, hash],
  ]) {
    const result = await handler({ source, action: 'musicUrl', info: { type: '128k', musicInfo } })
    assert.equal(result, base + '/lx/v1/stream/local')
    assert.equal(params.get('id'), id)
    assert.equal(params.get('source'), source)
  }
  await assert.rejects(handler({ action: 'lyric', source: 'wy' }))
})
