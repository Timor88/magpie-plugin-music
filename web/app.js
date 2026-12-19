'use strict'
const $ = (selector) => document.querySelector(selector)
const results = $('#results'),
  audio = $('audio'),
  source = $('#source')
let platforms = [],
  active,
  previous,
  toastTimer
const names = (id) => platforms.find((p) => p.id === id)?.name || id
function el(tag, text, css) {
  const node = document.createElement(tag)
  if (text != null) node.textContent = text
  if (css) node.className = css
  return node
}
function notify(message) {
  clearTimeout(toastTimer)
  $('#toast').textContent = message
  $('#toast').hidden = false
  toastTimer = setTimeout(() => ($('#toast').hidden = true), 4800)
}
function show(title, content) {
  $('dialog h2').textContent = title
  $('pre').textContent = content
  $('dialog').showModal()
}
function api(route, values = {}) {
  const query = new URLSearchParams()
  for (const [k, value] of Object.entries(values))
    for (const v of [value].flat()) if (v !== undefined && v !== '') query.append(k, v)
  return 'api/v1/' + route + '?' + query
}
async function request(route, values, signal) {
  const saving = route === 'music/download'
  const timeout = AbortSignal.timeout(saving ? 245000 : 40000)
  const res = await fetch(api(route, values), {
    method: saving ? 'POST' : 'GET',
    headers: { 'X-Music-Client': document.body.dataset.client },
    signal: signal ? AbortSignal.any([timeout, signal]) : timeout,
  })
  const body = await res.json()
  if (!res.ok || body.code !== 200) throw Error(body.msg || '请求失败')
  return body.data
}
function cover(song) {
  const fallback = el('span', '♫', 'art')
  if (!/^https?:\/\//i.test(song.cover)) return fallback
  const img = el('img', null, 'art')
  img.alt = ''
  img.loading = 'lazy'
  img.onerror = () => img.replaceWith(fallback)
  img.src = song.cover.replace(/^http:/i, 'https:')
  return img
}
function query(song) {
  return {
    source: song.source,
    id: song.id,
    name: song.name,
    artist: song.artist,
    quality: $('#quality').value,
  }
}
async function play(song) {
  $('#playing').replaceChildren(cover(song), el('strong', song.name + ' · ' + song.artist))
  $('footer').hidden = false
  audio.src = api('music/stream', query(song))
  try {
    await audio.play()
  } catch (e) {
    if (e.name !== 'AbortError') notify('该音源暂时无法播放，请更换平台或音质')
  }
}
function action(label, fn) {
  const button = el('button', label)
  button.onclick = async () => {
    button.disabled = true
    try {
      await fn()
    } catch (e) {
      notify(e.message)
    } finally {
      button.disabled = false
    }
  }
  return button
}
function songRow(song, kind) {
  const row = el('div', null, 'row'),
    info = el('div', null, 'info')
  const single = kind === 'song'
  const open = () =>
    single
      ? play(song)
      : load(
          {
            title: song.name,
            route: kind === 'chart' ? 'ranking/toplist' : kind + '/detail',
            params: { source: song.source, id: song.id },
            kind: 'song',
          },
          true,
        )
  const title = action(song.name || '未命名', open)
  title.title = single ? '播放 ' + song.name : '查看 ' + song.name
  const details = single
    ? [song.artist, song.album]
    : [song.creator, song.track_count && song.track_count + ' 首']
  info.append(title, el('span', [...details, names(song.source)].filter(Boolean).join(' · '), 'meta'))
  row.append(cover(song), info)
  if (single) {
    const duration = song.duration
      ? Math.floor(song.duration / 60) + ':' + String(song.duration % 60).padStart(2, '0')
      : ''
    row.append(
      el('span', duration, 'time'),
      action('歌词', async () => {
        const data = await request('music/lyric', query(song))
        show(song.name, data?.lyric || '暂未获取到歌词')
      }),
      action('保存', async () => {
        notify('正在保存「' + song.name + '」')
        const data = await request('music/download', query(song))
        notify('已保存至 ' + data.path)
      }),
      action('播放', open),
    )
  } else row.append(action('查看 ›', open))
  return row
}
function fileRow(file) {
  const row = el('div', null, 'row'),
    info = el('div', null, 'info')
  info.append(
    el('strong', file.name),
    el(
      'div',
      new Date(file.modified * 1000).toLocaleString() +
        ' · ' +
        (file.size / 1048576).toFixed(1) +
        ' MB',
      'meta',
    ),
  )
  row.append(cover({}), info)
  return row
}
function render(rows, kind) {
  results.replaceChildren()
  $('#count').textContent = rows.length + (kind === 'file' ? ' 个文件' : ' 项')
  if (!rows.length)
    results.append(
      el(
        'p',
        kind === 'file' ? '下载目录中还没有音频文件。' : '暂无结果，请更换关键词或音乐平台。',
        'empty',
      ),
    )
  let offset = 0
  function more() {
    for (const row of rows.slice(offset, offset + 40))
      results.append(kind === 'file' ? fileRow(row) : songRow(row, kind))
    offset += 40
    if (offset < rows.length) {
      const next = action('加载更多', () => {
        next.remove()
        more()
      })
      results.append(next)
    }
  }
  more()
}
let current
async function load(view, detail = false) {
  active?.abort()
  const { signal } = (active = new AbortController())
  previous = detail ? current : null
  current = view
  $('#back').hidden = !previous
  $('#discover').classList.toggle('active', view.kind !== 'file')
  $('#library').classList.toggle('active', view.kind === 'file')
  $('#title').textContent = view.title
  $('#count').textContent = ''
  results.replaceChildren(el('p', '正在读取…', 'empty'))
  try {
    const data = await request(view.route, view.params, signal)
    if (signal.aborted) return
    const rows = Array.isArray(data)
      ? data
      : (data?.songs ?? data?.playlists ?? data?.albums ?? data?.toplists ?? data?.files ?? [])
    render(rows, data?.type || view.kind)
    if (data?.failed_sources?.length)
      notify(data.failed_sources.map(names).join('、') + ' 搜索失败，已显示其他来源的结果')
  } catch (e) {
    if (!signal.aborted)
      results.replaceChildren(
        el('p', e.name === 'TimeoutError' ? '平台响应超时，请切换来源。' : e.message, 'empty'),
        action('重试', () => load(view)),
      )
  }
}
function rankedSource() {
  const chosen = platforms.find((p) => p.id === source.value)
  if (chosen && !chosen.charts) {
    notify('该平台暂无榜单，请切换来源')
    return
  }
  return chosen?.id || 'apple'
}
function hot() {
  const id = rankedSource()
  if (id)
    load({
      title: names(id) + ' · 热门歌曲',
      route: 'ranking/hot',
      params: { source: id, limit: 20 },
      kind: 'song',
    })
}
function charts() {
  const id = rankedSource()
  if (id)
    load({
      title: names(id) + ' · 排行榜',
      route: 'ranking/toplists',
      params: { sources: id },
      kind: 'chart',
    })
}
function search() {
  const q = $('#q').value.trim()
  if (!q) return hot()
  const kind = $('#type').value
  load({
    title: '搜索结果',
    route: 'music/search',
    params: { q, type: kind, sources: source.value || ['qq', 'netease', 'apple'] },
    kind,
  })
}
$('#search button').onclick = search
$('#q').onkeydown = (e) => {
  if (e.key === 'Enter' && !e.isComposing) search()
}
$('#discover').onclick = $('#hot').onclick = hot
$('#charts').onclick = charts
$('#library').onclick = () => load({ title: '最近下载', route: 'downloads', kind: 'file' })
$('#back').onclick = () => load(previous)
source.onchange = () =>
  current?.route === 'music/search' ? search() : current?.kind === 'chart' ? charts() : hot()
$('#close').onclick = () => {
  audio.pause()
  audio.removeAttribute('src')
  audio.load()
  $('footer').hidden = true
}
$('#dismiss').onclick = () => $('dialog').close()
$('#settings').onclick = () =>
  show(
    '本地音乐服务',
    [
      location.origin + '/api/v1',
      '已接入 ' + platforms.length + ' 个平台',
      '',
      '多平台搜索同时查询 QQ 音乐、网易云和 Apple Music。榜单默认显示 Apple Music。',
      '',
      '在 Magpie 的插件选项中修改端口、下载目录和默认音质，重新启用插件后生效。仅保存你有权下载的内容。',
    ].join('\n'),
  )
async function boot() {
  try {
    const data = await request('platforms')
    platforms = data.platforms
    for (const p of platforms) source.add(new Option(p.name, p.id))
    if (![...$('#quality').options].some((o) => o.value === data.quality))
      $('#quality').add(new Option(data.quality, data.quality))
    $('#quality').value = data.quality
    $('#status').textContent = '服务在线'
    $('#settings').classList.add('online')
    hot()
  } catch {
    $('#status').textContent = '连接失败'
    results.replaceChildren(action('重新连接', boot))
  }
}
boot()
