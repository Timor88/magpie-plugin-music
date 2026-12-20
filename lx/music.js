/**
 * @name Magpie Music
 * @description 由同一台电脑上的 Magpie Music 插件提供音频，请保持插件开启。
 * @version 0.3.0
 * @author Timor88
 * @homepage https://github.com/Timor88/magpie-plugin-music
 */
;(() => {
  const { EVENT_NAMES, on, send, request } = globalThis.lx
  const base = '__LX_BASE__'
  const sources = __LX_SOURCES__
  const field = (obj, key) => obj && obj[key]
  on(EVENT_NAMES.request, async ({ source, action, info }) => {
    if (action !== 'musicUrl' || !Object.prototype.hasOwnProperty.call(sources, source))
      throw Error('Magpie 不支持该音源')
    const song = info.musicInfo
    const meta = song.meta || song
    const qualities = meta._qualitys || song._qualitys || {}
    let id = song.songmid || meta.songId || song.songId
    if (source === 'mg') id = meta.copyrightId || song.copyrightId || id
    if (source === 'kg')
      id =
        meta.hash ||
        song.hash ||
        field(qualities['128k'], 'hash') ||
        field(qualities[info.type], 'hash')
    if (source === 'kw') id = String(id || '').replace(/^MUSIC_/i, '')
    if (!id) throw Error('缺少歌曲 ID')
    const params = { source, id, type: info.type }
    if (source === 'kg') {
      for (const q of ['128k', '320k', 'flac', 'flac24bit']) {
        const hash = field(qualities[q], 'hash')
        if (hash) params[q] = hash
      }
      if (meta.albumAudioId) params.audioId = meta.albumAudioId
      if (meta.albumId) params.albumId = meta.albumId
    }
    if (source === 'mg') {
      params.name = song.name || song.songname || ''
      params.singer = song.singer || ''
    }
    const query = Object.keys(params)
      .map((k) => k + '=' + encodeURIComponent(String(params[k])))
      .join('&')
    return new Promise((resolve, reject) => {
      request(
        base + '/lx/v1/url?' + query,
        { method: 'GET', timeout: 30000, headers: { 'X-Music-LX': '1' } },
        (err, resp) => {
          if (err || !resp) return reject(Error('请检查本机 Magpie Music 服务'))
          try {
            const body = typeof resp.body === 'string' ? JSON.parse(resp.body) : resp.body
            if (body && body.code === 200 && body.data.url.indexOf(base + '/lx/v1/stream/') === 0)
              return resolve(body.data.url)
            reject(Error((body && body.msg) || '音源暂不可用'))
          } catch {
            reject(Error('Magpie 返回格式错误'))
          }
        },
      )
    })
  })
  send(EVENT_NAMES.inited, { openDevTools: false, sources })
})()
