'use strict'
const $ = (selector) => document.querySelector(selector)
const results = $('#results'),
  audio = $('audio')
let platforms = [],
  features = [],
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
  setPanelTitle($('#lyrics'), title)
  $('pre').textContent = content
  $('#lyrics').showModal()
  $('pre').scrollTop = 0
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
  const failures = res.headers.get('X-Music-Failed-Sources')
  if (failures && body.data) body.data.failed_sources = failures.split(',')
  return body.data
}
function cover(song) {
  const fallback = el('span', null, 'art')
  fallback.append(icon('note'))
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
const paths = {
  compass: 'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0ZM16 8l-2.4 5.6L8 16l2.4-5.6Z',
  download: 'M12 3v12m-5-5 5 5 5-5M3 15v4q0 2 2 2h14q2 0 2-2v-4',
  user: 'M16 8a4 4 0 1 1-8 0 4 4 0 1 1 8 0ZM4 21v-1a8 6 0 0 1 16 0v1',
  radio:
    'M14 12a2 2 0 1 1-4 0 2 2 0 1 1 4 0ZM8 7a6 6 0 0 0 0 10m8 0a6 6 0 0 0 0-10M5 4a10 10 0 0 0 0 16m14 0a10 10 0 0 0 0-16',
  settings:
    'M3 7h4m6 0h8M3 17h8m6 0h4M13 7a3 3 0 1 1-6 0 3 3 0 1 1 6 0Zm4 10a3 3 0 1 1-6 0 3 3 0 1 1 6 0Z',
  wave: 'M2 10v4m5-8v12m5-16v20m5-14v8m5-6v4',
  search: 'M18 10.5a7.5 7.5 0 1 1-15 0 7.5 7.5 0 1 1 15 0Zm-2 5.5 5 5',
  flame:
    'M12 2c2 6-4 6-3 11-2-1-3-3-3-4-5 7 0 13 6 13 7 0 11-8 5-14 0 0 .1 2-1 3 .6-4-1-7-4-9Zm0 20c-3 0-4-4 0-7 .1 2 3 2 2 5',
  chart: 'M4 19v-7m8 7V4m8 15V8',
  layers: 'M2 7 12 2l10 5-10 5Zm0 5 10 5 10-5M2 17l10 5 10-5',
  folder: 'M3 6q0-2 2-2h5l2 3h7q2 0 2 2v9q0 2-2 2H5q-2 0-2-2ZM3 10h18',
  refresh: 'M20 10a8 8 0 1 0-1 7M20 4v6h-6',
  back: 'm14 5-7 7 7 7',
  more: 'm9 5 7 7-7 7',
  play: 'M6 5q0-2.2 2-1l12 7q1.8 1 0 2L8 20q-2 1.2-2-1Z',
  pause: 'M6 4h4v16H6zM14 4h4v16h-4z',
  prev: 'M4 5h2v14H4zM19 5 8 12l11 7Z',
  next: 'M20 5h-2v14h2zM5 5l11 7-11 7Z',
  volume: 'M3 9h4l5-4v14l-5-4H3ZM16 8q4 4 0 8m3-11q7 7 0 14',
  muted: 'M3 9h4l5-4v14l-5-4H3ZM16 10l5 5m0-5-5 5',
  close: 'M6 6l12 12M6 18 18 6',
  lyrics: 'M5 4h14q2 0 2 2v10q0 2-2 2h-8l-5 3v-3H5q-2 0-2-2V6q0-2 2-2ZM7.5 9h9m-9 4h6',
  copy: 'M11 9h8q2 0 2 2v8q0 2-2 2h-8q-2 0-2-2v-8q0-2 2-2ZM15 5q0-2-2-2H5q-2 0-2 2v8q0 2 2 2',
  note: 'M9 17V6l11-3v12M9 17q0 4-4 4a2.5 2.5 0 1 1 0-5h4m11-1q0 4-4 4a2.5 2.5 0 1 1 0-5h4',
  check: 'm4 12 5 5L20 6',
}
function icon(name) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
  svg.setAttribute('viewBox', '0 0 24 24')
  svg.setAttribute('aria-hidden', 'true')
  svg.setAttribute('class', 'ico ' + name)
  const path = document.createElementNS(svg.namespaceURI, 'path')
  path.setAttribute('d', paths[name])
  svg.append(path)
  return svg
}
document.querySelectorAll('[data-icon]').forEach((node) => node.prepend(icon(node.dataset.icon)))
function iconButton(button, name, label) {
  const previousIcon = button.querySelector('.ico')
  if (button.title === label && previousIcon?.classList.contains(name)) return button
  button.setAttribute('aria-label', label)
  button.title = label
  if (previousIcon) previousIcon.replaceWith(icon(name))
  else button.append(icon(name))
  return button
}
function setPanelTitle(panel, title) {
  const h = panel.querySelector('h2')
  h.replaceChildren(icon(h.dataset.icon), title)
}
function time(seconds) {
  const total = Number.isFinite(seconds) ? Math.max(0, Math.floor(seconds)) : 0
  return Math.floor(total / 60) + ':' + String(total % 60).padStart(2, '0')
}
let queue = [],
  position = -1,
  track
const keyOf = (song) => song.source + ':' + song.id
function updatePlayer() {
  const paused = audio.paused
  iconButton($('#pause'), paused ? 'play' : 'pause', paused ? '继续播放' : '暂停')
  $('#prev').disabled = position <= 0
  $('#next').disabled = position + 1 >= queue.length
  document.querySelectorAll('[data-song]').forEach((row) => {
    const selected = track && row.dataset.song === keyOf(track)
    row.classList.toggle('playing', !!selected)
    const playing = selected && !paused
    iconButton(row.querySelector('.listen'), playing ? 'pause' : 'play', playing ? '暂停' : '播放')
  })
}
function updateTime() {
  const progress = $('#progress')
  const duration = Number.isFinite(audio.duration) ? audio.duration : 0
  musicGlass.seek(progress, audio, duration)
  $('#elapsed').textContent = time(audio.currentTime)
  $('#duration').textContent = time(duration)
  progress
    .querySelector('input')
    ?.setAttribute('aria-valuetext', time(audio.currentTime) + ' / ' + time(duration))
}
function updateVolume() {
  const off = audio.muted || audio.volume === 0
  iconButton($('#mute'), off ? 'muted' : 'volume', off ? '取消静音' : '静音')
  musicGlass.volume($('#volume'), audio)
}
async function resume() {
  try {
    await audio.play()
  } catch (e) {
    if (e.name !== 'AbortError' && !audio.error) notify('请点击播放重试')
  }
}
function playAt(index) {
  if (!queue[index]) return
  position = index
  track = queue[index]
  const details = el('div', null, 'info')
  details.append(el('strong', track.name), el('span', track.artist || names(track.source), 'meta'))
  $('#playing').replaceChildren(cover(track), details)
  $('footer').hidden = false
  audio.src = api('music/stream', query(track))
  updatePlayer()
  updateTime()
  updateVolume()
  return resume()
}
function toggle() {
  if (!track) return
  if (audio.error) return playAt(position)
  if (audio.paused) return resume()
  audio.pause()
}
audio.onplay = audio.onpause = updatePlayer
audio.onended = () => playAt(position + 1)
audio.onerror = () => {
  if (track) {
    updatePlayer()
    notify('该音源暂时无法播放，请更换平台或音质')
  }
}
audio.ontimeupdate = audio.ondurationchange = updateTime
audio.onvolumechange = updateVolume
$('#pause').onclick = toggle
$('#prev').onclick = () => playAt(position - 1)
$('#next').onclick = () => playAt(position + 1)
$('#mute').onclick = () => {
  if (!audio.volume) {
    audio.volume = 1
    audio.muted = false
  } else audio.muted = !audio.muted
}
$('#close').onclick = () => {
  track = undefined
  position = -1
  queue = []
  audio.pause()
  audio.removeAttribute('src')
  audio.load()
  $('footer').hidden = true
  updatePlayer()
}
$('#dismiss').onclick = () => $('#lyrics').close()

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
function songRow(song, kind, rows, index) {
  const row = el('div', null, 'row'),
    info = el('div', null, 'info')
  const single = kind === 'song'
  const open = () => {
    if (!single)
      return load(
        {
          title: song.name,
          route: kind === 'chart' ? 'ranking/toplist' : kind + '/detail',
          params: { source: song.source, id: song.id },
          kind: 'song',
        },
        current,
      )
    if (
      track &&
      keyOf(track) === keyOf(song) &&
      audio.getAttribute('src') === api('music/stream', query(song))
    )
      return toggle()
    queue = rows
    return playAt(index)
  }
  const title = action(song.name || '未命名', open)
  title.title = (single ? '播放 ' : '查看 ') + song.name
  const details = single
    ? song.artist
    : [song.creator, song.track_count && song.track_count + ' 首'].filter(Boolean).join(' · ')
  const subtitle = el('span', details || names(song.source), 'meta')
  if (details && song.source) subtitle.append(el('span', ' · ' + names(song.source), 'compact-source'))
  subtitle.title = [details, song.album, names(song.source)].filter(Boolean).join(' · ')
  info.append(title, subtitle)
  const num = el('span', String(index + 1).padStart(2, '0'), 'number')
  row.append(num, cover(song), info)
  const origin = el('span', names(song.source), 'origin')
  if (single) {
    row.dataset.song = keyOf(song)
    const album = el('span', song.album || '—', 'album')
    album.title = song.album || ''
    const lyrics = iconButton(
      action('', async () => {
        const data = await request('music/lyric', query(song))
        show(song.name, data?.lyric || '暂未获取到歌词')
      }),
      'lyrics',
      '歌词',
    )
    const save = iconButton(
      action('', async () => {
        notify('正在保存「' + song.name + '」')
        const data = await request('music/download', query(song))
        notify('已保存至 ' + data.path)
        iconButton(save, 'check', '已保存，再次保存')
        if (current?.kind === 'file') openFiles()
      }),
      'download',
      '保存',
    )
    const listen = iconButton(action('', open), 'play', '播放')
    listen.className = 'listen'
    const actions = el('div', null, 'row-actions')
    const extra = iconButton(
      action('', () => openSource(song.source, song)),
      'settings',
      '歌曲详情与音质',
    )
    actions.append(extra, lyrics, save, listen)
    row.append(album, origin, el('span', song.duration ? time(song.duration) : '—', 'time'), actions)
  } else {
    row.classList.add('collection')
    const more = action('查看', open)
    more.append(icon('more'))
    row.append(origin, more)
  }
  return row
}
function fileRow(file) {
  const row = el('div', null, 'row file')
  const title = el('strong', file.name)
  title.title = file.name
  const stamp = new Date(file.modified * 1000).toLocaleString('zh-CN', {
    dateStyle: 'medium',
    timeStyle: 'short',
  })
  const type = file.name.split('.').pop().toUpperCase()
  row.append(
    cover({}),
    title,
    el('span', type, 'origin'),
    el('span', stamp, 'meta'),
    el('span', (file.size / 1048576).toFixed(1) + ' MB', 'time'),
  )
  return row
}
function placeholder(label, type = 'note') {
  const box = el('div', null, 'empty')
  box.append(icon(type), el('p', label))
  results.replaceChildren(box)
  return box
}
function render(rows, kind) {
  results.replaceChildren()
  const units = {
    file: ' 个文件',
    song: ' 首',
    chart: ' 个榜单',
    album: ' 张专辑',
    playlist: ' 个歌单',
  }
  $('#count').textContent = rows.length + (units[kind] || ' 项')
  if (!rows.length) {
    placeholder(
      kind === 'file'
        ? $('#find-file').value.trim()
          ? '没有匹配的文件。'
          : '下载目录中还没有音频文件。'
        : '暂无结果，请更换关键词或音乐平台。',
      kind === 'file' ? 'folder' : 'search',
    )
    return
  }
  let offset = 0
  function more() {
    const end = Math.min(offset + 40, rows.length)
    const batch = document.createDocumentFragment()
    for (; offset < end; offset++) {
      const item = rows[offset]
      batch.append(kind === 'file' ? fileRow(item) : songRow(item, kind, rows, offset))
    }
    results.append(batch)
    if (offset < rows.length) {
      const next = action('加载更多', () => {
        next.remove()
        more()
      })
      next.className = 'load-more'
      results.append(next)
    }
    if (track) updatePlayer()
  }
  more()
}
let current, lastBrowse, files
function rememberBrowse() {
  if (current && current.kind !== 'file' && current.kind !== 'catalog')
    lastBrowse = { current, previous }
}
function filterFiles() {
  if (!files || current?.kind !== 'file') return
  const filter = $('#find-file').value.trim().toLowerCase()
  render(
    files.filter((file) => file.name.toLowerCase().includes(filter)),
    'file',
  )
}
function openFiles() {
  rememberBrowse()
  load({ title: '最近下载', route: 'downloads', kind: 'file' })
}
$('#find-file').oninput = filterFiles
$('#edit-folder').onclick = () => $('#settings').click()
$('#refresh').onclick = openFiles
function selectView(view) {
  const library = view.kind === 'file'
  const catalog = view.kind === 'catalog'
  $('#browse').hidden = library || catalog
  $('#downloads').hidden = !library
  $('#platforms').hidden = !catalog
  $('.list').hidden = catalog
  for (const id of ['discover', 'library', 'catalog']) {
    const button = $('#' + id)
    const selected = id === (catalog ? 'catalog' : library ? 'library' : 'discover')
    button.classList.toggle('active', selected)
    if (selected) button.setAttribute('aria-current', 'page')
    else button.removeAttribute('aria-current')
  }
  $('#hot').setAttribute('aria-pressed', view.route === 'ranking/hot')
  $('#charts').setAttribute('aria-pressed', view.route.startsWith('ranking/toplist'))
  $('#recommend').setAttribute('aria-pressed', (previous || view).route === 'playlist/recommend')
  $('#playlist-pages').hidden = true
  $('#categories').setAttribute('aria-pressed', (previous || view).route === 'playlist/category')
  $('#personal').setAttribute('aria-pressed', (previous || view).route === 'playlist/user')
  $('#back').hidden = !previous
  $('#title').textContent = view.title
  $('#count').textContent = ''
}
async function load(view, parent = null) {
  active?.abort()
  const { signal } = (active = new AbortController())
  previous = parent
  current = view
  selectView(view)
  if (view.route === 'prompt') {
    placeholder('输入关键词或粘贴音乐分享链接。', 'search')
    return
  }
  placeholder('正在读取…', 'wave').classList.add('loading')
  if (view.kind === 'file') {
    files = null
    $('#folder').textContent = '正在读取…'
    request('settings', {}, signal)
      .then((data) => {
        if (!signal.aborted) $('#folder').textContent = data.options.downloadDir
      })
      .catch(() => {
        if (!signal.aborted) $('#folder').textContent = '请在音乐设置中查看保存路径'
      })
  }
  try {
    const data = await request(view.route, view.params, signal)
    if (signal.aborted) return
    const rows = Array.isArray(data)
      ? data
      : (data?.songs ?? data?.playlists ?? data?.albums ?? data?.toplists ?? data?.files ?? [])
    if (view.kind === 'file') {
      files = rows
      filterFiles()
    } else {
      if (data?.resolved_type) {
        const name = { song: '单曲', playlist: '歌单', album: '专辑' }[data.resolved_type]
        $('#title').textContent =
          names(data.source) +
          ' · ' +
          name +
          ' · ' +
          (data.collection?.name || data.songs?.[0]?.name || '链接解析')
      }
      render(rows, data?.type || view.kind)
      if (view.route === 'playlist/user' || view.route === 'playlist/category')
        renderPlaylistPages(view, data)
    }
    if (data?.failed_sources?.length)
      notify(data.failed_sources.map(names).join('、') + ' 请求失败，已显示其他来源的结果')
  } catch (e) {
    if (signal.aborted) return
    const errorBox = placeholder(
      e.name === 'TimeoutError' ? '平台响应超时，请切换来源。' : e.message,
      'refresh',
    )
    errorBox.append(action('重试', () => load(view, parent)))
    if (view.route === 'playlist/user')
      errorBox.append(action('账号管理', () => $('#accounts').click()))
  }
}

function rankedSource() {
  const id = platforms.find((p) => p.id === selectedSource && p.charts)?.id
  if (!id)
    load({
      route: 'prompt',
      kind: 'song',
      title: names(selectedSource) + ' · 暂无榜单',
    })
  return id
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
function recommend() {
  const p = platforms.find((p) => p.id === selectedSource)
  if (p?.capabilities.recommend === 'unsupported') {
    load({ route: 'prompt', kind: 'song', title: p.name + ' · 暂无推荐歌单' })
    return
  }
  return load({
    title: names(selectedSource) + ' · 推荐歌单',
    route: 'playlist/recommend',
    params: { sources: selectedSource },
    kind: 'playlist',
  })
}
function sharedLink() {
  return /^(?:https?:\/\/|spotify:)/i.test($('#q').value.trim())
}
$('#q').oninput = () => {
  const type = $('#type')
  const link = sharedLink()
  musicGlass.search($('#search-action'), link ? '解析' : '搜索', search)
  if (link && type.options[0].value !== 'auto') {
    type.add(new Option('自动', 'auto'), 0)
    type.value = 'auto'
  } else if (!link && type.options[0].value === 'auto') {
    type.remove(0)
  }
}
function search() {
  const q = $('#q').value.trim()
  if (!q) return hot()
  const kind = $('#type').value
  if (sharedLink()) {
    return load({
      title: '链接解析',
      route: 'music/resolve',
      params: { q, type: kind },
      kind: 'song',
    })
  }
  load({
    title: '搜索结果',
    route: 'music/search',
    params: { q, type: kind, sources: selectedSource },
    kind,
  })
}
musicGlass.search($('#search-action'), '搜索', search)
$('#q').onkeydown = (e) => {
  if (e.key === 'Enter' && !e.isComposing) search()
}
$('#hot').onclick = hot
$('#discover').onclick = () => {
  if (['catalog', 'file'].includes(current?.kind) && lastBrowse?.current) {
    return load(lastBrowse.current, lastBrowse.previous)
  }
  hot()
}
$('#type').onchange = () => {
  if ($('#q').value.trim()) search()
}
$('#charts').onclick = charts
$('#recommend').onclick = recommend
$('#library').onclick = openFiles
$('#back').onclick = () => load(previous)
function refreshSource() {
  const view = previous || current
  if (view?.route === 'music/search' && !sharedLink()) search()
  else if (view?.route === 'playlist/recommend') recommend()
  else if (
    view?.route === 'playlist/category' &&
    supportsPlaylists(selectedSource, 'playlist_categories')
  ) {
    hot()
    openCategories(selectedSource)
  } else if (view?.route === 'playlist/user' && supportsPlaylists(selectedSource, 'user_playlists'))
    openPersonal(selectedSource)
  else if (view?.kind === 'chart') charts()
  else hot()
}
async function boot() {
  try {
    const data = await request('platforms')
    platforms = data.platforms
    features = data.features
    initializeSources(data)
    if (![...$('#quality').options].some((o) => o.value === data.quality))
      $('#quality').add(new Option(data.quality, data.quality))
    $('#quality').value = data.quality
    $('#status').textContent = '服务在线'
    $('#settings').title = '音乐设置 · 服务在线'
    $('#settings').classList.add('online')
    $('#catalog').disabled = false
    if (!current) hot()
  } catch {
    $('#status').textContent = '连接失败'
    $('#settings').title = '音乐设置 · 连接失败'
    results.replaceChildren(action('重新连接', boot))
  }
}
document.addEventListener('DOMContentLoaded', () => {
  musicGlass.mountSurfaces()
  boot()
})
