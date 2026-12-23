'use strict'
const platformPanel = $('#source-panel')
const featureFilter = $('#feature-filter')
const textFilter = $('#platform-filter')
const matrix = $('.matrix')
const states = { supported: '已接入', unsupported: '不支持', unstable: '不稳定', preview: '仅试听' }
function drawCatalog() {
  const feature = featureFilter.value
  const term = textFilter.value.trim().toLowerCase()
  const visible = platforms.filter(
    (p) =>
      (p.name + ' ' + p.id).toLowerCase().includes(term) &&
      (!feature || p.capabilities[feature] !== 'unsupported'),
  )
  const columns = feature ? features.filter((f) => f.id === feature) : features
  const tr = el('tr')
  for (const title of ['平台 / ID', ...columns.map((f) => f.name)]) {
    const cell = el('th', title)
    cell.scope = 'col'
    tr.append(cell)
  }
  $('#platforms thead').replaceChildren(tr)
  const rows = visible.map((p) => {
    const row = el('tr'),
      label = el('th'),
      name = el('button', p.name)
    label.scope = 'row'
    name.append(el('code', p.id))
    name.setAttribute('aria-label', p.name + ' 平台详情')
    name.onclick = () => openSource(p.id)
    label.append(name)
    row.append(label)
    for (const f of columns) {
      const state = p.capabilities[f.id]
      const td = el('td')
      const mark = el(
        'span',
        state === 'supported' ? '✓' : state === 'unsupported' ? '—' : states[state],
        state,
      )
      mark.setAttribute('aria-hidden', 'true')
      td.append(mark, el('span', states[state], 'visually-hidden'))
      td.title = p.name + ' · ' + f.name + ' · ' + states[state]
      row.append(td)
    }
    return row
  })
  $('#platforms tbody').replaceChildren(...rows)
  $('#platform-count').textContent = rows.length + ' 个平台 · ' + columns.length + ' 项能力'
  $('#platform-empty').hidden = !!rows.length
  matrix.scrollTo(0, 0)
}
$('#catalog').onclick = () => {
  rememberBrowse()
  active?.abort()
  current = { kind: 'catalog', route: 'platforms', title: '平台能力' }
  previous = null
  selectView(current)
  if (featureFilter.length === 1) for (const f of features) featureFilter.add(new Option(f.name, f.id))
  drawCatalog()
}
featureFilter.onchange = drawCatalog
textFilter.oninput = drawCatalog

let sourceController
$('#leave-source').onclick = () => platformPanel.close()
platformPanel.onclose = () => {
  if (platformPanel.open) return
  sourceController?.abort()
  $('#source-tools').replaceChildren()
}
function openSource(id, song) {
  const p = platforms.find((x) => x.id === id)
  if (!p) return notify('找不到该平台')
  sourceController?.abort()
  const { signal } = (sourceController = new AbortController())
  const tools = $('#source-tools'),
    msg = $('#source-message'),
    options = $('#quality-options'),
    probe = $('#probe')
  msg.textContent = ''
  setPanelTitle(platformPanel, p.name + ' · ' + (song ? '歌曲详情' : '平台详情'))
  function choose() {
    platformPanel.close()
    selectSource(id)
  }
  const supports = (feature) => p.capabilities[feature] !== 'unsupported'
  if (song) {
    const section = el('div', null, 'track-info')
    const address = el('input')
    address.readOnly = true
    address.hidden = true
    address.setAttribute('aria-label', '临时播放地址')
    address.onclick = () => address.select()
    const getURL = action('获取临时播放地址', async () => {
      msg.textContent = ''
      address.hidden = true
      try {
        const result = await request('music/url', query(song), signal)
        if (signal.aborted) return
        if (!/^https?:\/\//i.test(result?.url)) throw Error()
        address.value = result.url
        address.hidden = false
        address.select()
        msg.textContent = '返回音质 ' + (result.quality || '自动') + '。地址有时效，请勿公开分享。'
      } catch {
        if (!signal.aborted) msg.textContent = '未取得播放地址，请检查账号或更换音质。'
      }
    })
    getURL.className = 'accent-btn'
    section.append(
      el('strong', song.name),
      el('p', [song.artist, song.album, 'ID ' + song.id].filter(Boolean).join(' · '), 'hint'),
      getURL,
      address,
    )
    tools.replaceChildren(section)
  } else if (!enabledSources.includes(id)) {
    const add = action('添加音源', () => {
      platformPanel.close()
      openSourceSettings(id, hot)
    })
    add.className = 'accent-btn'
    tools.replaceChildren(add)
  } else {
    const links = el('div', null, 'source-actions')
    const browse = el('button', '在此平台搜索', 'accent-btn')
    browse.onclick = () => {
      choose()
      $('#q').value = ''
      $('#q').oninput()
      $('#type').value = 'song'
      load({ route: 'prompt', kind: 'song', title: p.name + ' · 搜索' })
      $('#q').focus()
    }
    links.append(browse)
    if (supports('recommend')) {
      const button = el('button', '推荐歌单', 'accent-btn')
      button.onclick = () => {
        choose()
        recommend()
      }
      links.append(button)
    }
    for (const [feature, label, run] of [
      ['playlist_categories', '歌单分类', () => openCategories(id)],
      ['user_playlists', '我的歌单', () => openPersonal(id)],
      ['qr_login', '扫码登录', () => $('#accounts').click()],
    ])
      if (supports(feature)) {
        const btn = action(label, () => {
          choose()
          run()
        })
        btn.className = 'accent-btn'
        links.append(btn)
      }
    tools.replaceChildren(links)
    const group = el('div', null, 'open-id'),
      type = el('select'),
      input = el('input'),
      open = el('button', '打开', 'primary')
    type.setAttribute('aria-label', '按 ID 打开')
    if (supports('playlist')) type.add(new Option('歌单', 'playlist'))
    if (supports('album')) type.add(new Option('专辑', 'album'))
    input.placeholder = '输入歌单或专辑 ID'
    input.maxLength = 512
    input.setAttribute('aria-label', '歌单或专辑 ID')
    open.onclick = () => {
      const value = input.value.trim()
      if (!value || /[\\/?#]/.test(value)) {
        msg.textContent = '请输入 ID。分享链接可在发现页直接解析。'
        input.focus()
        return
      }
      choose()
      load({
        title: p.name + ' · ' + type.selectedOptions[0].text,
        route: type.value + '/detail',
        params: { source: id, id: value },
        kind: 'song',
      })
    }
    input.onkeydown = (e) => {
      if (e.key === 'Enter' && !e.isComposing) open.click()
    }
    group.append(type, input, open)
    if (type.length) tools.append(group)
  }
  const notes = features
    .filter((f) => ['unstable', 'preview'].includes(p.capabilities[f.id]))
    .map((f) => f.name + ' · ' + states[p.capabilities[f.id]])
  if (notes.length) tools.append(el('p', notes.join('，'), 'hint'))
  async function qualities(check = false) {
    probe.disabled = true
    options.textContent = check ? '正在检测当前账号…' : '正在读取音质…'
    try {
      const data = await request('music/qualities', { source: id, probe: check }, signal)
      if (signal.aborted) return
      const choices = check ? data.available : data.qualities
      options.replaceChildren()
      for (const item of choices || []) {
        const b = el('button', item.label || item.value)
        b.title = [item.format, item.bitrate && item.bitrate + ' kbps', item.vip && '可能需要会员']
          .filter(Boolean)
          .join(' · ')
        b.setAttribute('aria-pressed', item.value === $('#quality').value)
        b.onclick = () => {
          const select = $('#quality')
          if (!Array.from(select.options).some((o) => o.value === item.value)) {
            const option = new Option(item.label || item.value, item.value)
            option.dataset.extraQuality = 'true'
            select.add(option)
          }
          select.value = item.value
          for (const other of options.querySelectorAll('button'))
            other.setAttribute('aria-pressed', other === b)
          msg.textContent = '已选择 ' + b.textContent + '，下次播放或保存时生效。'
        }
        options.append(b)
      }
      if (!options.childElementCount)
        options.textContent = check ? '未检测到可用音质，请检查登录状态。' : '该平台暂无可选音质。'
    } catch {
      if (!signal.aborted) options.textContent = '音质查询失败，请稍后重试。'
    } finally {
      if (!signal.aborted) probe.disabled = false
    }
  }
  probe.onclick = () => qualities(true)
  platformPanel.showModal()
  platformPanel.scrollTop = 0
  qualities()
}
