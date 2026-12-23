'use strict'

function supportsPlaylists(id, feature) {
  return platforms.some((p) => p.id === id && p.capabilities[feature] === 'supported')
}
async function openPersonal(id) {
  if (!supportsPlaylists(id, 'user_playlists')) {
    $('#accounts').click()
    return
  }
  if (!enabledSources.includes(id)) return openSourceSettings(id, () => openPersonal(id))
  if (id === 'spotify') {
    try {
      if (await window.openSpotifyPersonal()) return
    } catch (err) {
      return notify(err.message)
    }
  }
  selectSource(id)
  return load({
    kind: 'playlist',
    route: 'playlist/user',
    title: names(id) + ' · 我的歌单',
    params: { source: id, page: 1, limit: 20 },
  })
}
$('#personal').onclick = () => openPersonal(selectedSource)

const categoryPanel = $('#category-dialog'),
  categorySource = $('#category-source'),
  categoryBody = $('#category-body'),
  categoryFilter = $('#category-filter')
let categoryController,
  categoryRows = []
function openCategories(id) {
  const choices = enabledSources.filter((value) => supportsPlaylists(value, 'playlist_categories'))
  if (!choices.length) return notify('已启用音源不支持歌单分类，请在「管理音源」添加其他平台')
  categoryPanel.showModal()
  function chooseCategory(value) {
    musicGlass.tabs(categorySource, sourceOptions(choices), value, chooseCategory, '歌单分类平台')
    readCategories(value)
  }
  chooseCategory(choices.includes(id) ? id : choices[0])
}
async function readCategories(id) {
  categoryController?.abort()
  const { signal } = (categoryController = new AbortController())
  categoryFilter.value = ''
  categoryFilter.disabled = true
  categoryRows = []
  categoryBody.replaceChildren(el('p', '正在获取分类…', 'hint'))
  try {
    const data = await request('playlist/categories', { source: id }, signal)
    if (signal.aborted) return
    categoryRows = data.categories
    categoryFilter.disabled = false
    drawCategories()
  } catch (e) {
    if (!signal.aborted)
      categoryBody.replaceChildren(
        el('p', e.name === 'TimeoutError' ? '读取超时，请重试。' : e.message, 'hint'),
        action('重试', () => readCategories(id)),
      )
  }
}
function drawCategories() {
  const term = categoryFilter.value.trim().toLowerCase()
  const groups = new Map()
  for (const row of categoryRows) {
    const group = row.group || '全部分类'
    if (!(group + ' ' + row.name).toLowerCase().includes(term)) continue
    if (!groups.has(group)) groups.set(group, [])
    groups.get(group).push(row)
  }
  categoryBody.replaceChildren()
  for (const [group, rows] of groups) {
    const tags = el('div', null, 'category-tags')
    for (const row of rows) {
      const button = action(row.name, () => {
        categoryPanel.close()
        selectSource(row.source)
        return load({
          kind: 'playlist',
          route: 'playlist/category',
          title: names(row.source) + ' · ' + row.name,
          params: { source: row.source, category: row.id, page: 1, limit: 20 },
        })
      })
      if (row.hot) button.className = 'accent-btn'
      tags.append(button)
    }
    categoryBody.append(el('h3', group), tags)
  }
  if (!groups.size)
    categoryBody.append(el('p', term ? '没有匹配的分类。' : '平台没有返回分类，请切换来源。', 'hint'))
}
$('#categories').onclick = () => openCategories(selectedSource)
$('#exit-category').onclick = () => categoryPanel.close()
categoryPanel.onclose = () => categoryController?.abort()
categoryFilter.oninput = drawCategories

function renderPlaylistPages(view, data) {
  const pages = $('#playlist-pages')
  const go = (page) => load({ ...view, params: { ...view.params, page } })
  const prev = action('上一页', () => go(data.page - 1)),
    next = action('下一页', () => go(data.page + 1))
  prev.disabled = data.page === 1
  next.disabled = !data.has_more
  pages.replaceChildren(prev, el('span', '第 ' + data.page + ' 页', 'meta'), next)
  if (view.route === 'playlist/category')
    pages.prepend(action('切换分类', () => openCategories(view.params.source)))
  else pages.prepend(action('账号管理', () => $('#accounts').click()))
  pages.hidden = false
  if (!data.playlists.length)
    placeholder(
      data.page > 1
        ? '已到最后一页，请返回上一页。'
        : view.route === 'playlist/user'
          ? '该账号暂无歌单。'
          : '该分类暂无歌单。',
    )
}
