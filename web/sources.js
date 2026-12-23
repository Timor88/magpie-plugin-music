'use strict'
let enabledSources = [],
  defaultSources = [],
  selectedSource = ''
const sourcesPanel = $('#sources-panel')
const sourceChoices = $('#source-choices')
const saveSources = $('#source-save')
const sourceSettings = $('#source-settings')
let draftSources, pendingSource, afterSourceSave

function sourceOptions(ids) {
  return ids.map((value) => ({ label: names(value), value }))
}

function selectSource(id) {
  selectedSource = enabledSources.includes(id) ? id : enabledSources[0]
  musicGlass.tabs(
    $('#source-menu'),
    sourceOptions(enabledSources),
    selectedSource,
    (value) => {
      selectSource(value)
      refreshSource()
    },
    '音乐来源',
  )
  sourceSettings.textContent = '管理音源 · 已启用 ' + enabledSources.length + ' 个'
}

function initializeSources(data) {
  defaultSources = data.default_sources
  enabledSources = data.enabled_sources
  selectSource(selectedSource)
  musicGlass.manage($('#manage-sources'), () => openSourceSettings())
  sourceSettings.disabled = false
  sourceSettings.onclick = () => openSourceSettings()
}

function updateSourceCount() {
  const n = draftSources.size
  $('#source-count').textContent = n ? '已选 ' + n + ' / ' + platforms.length : '至少选择一个音源'
  saveSources.disabled = !n
}
function openSourceSettings(id, afterSave) {
  draftSources = new Set(enabledSources)
  pendingSource = id
  afterSourceSave = afterSave
  if (id) draftSources.add(id)
  $('#source-error').hidden = true
  sourceChoices.replaceChildren(
    ...platforms.map((p) => {
      const label = el('label'),
        input = el('input')
      input.type = 'checkbox'
      input.value = p.id
      input.checked = draftSources.has(p.id)
      input.onchange = () => {
        if (input.checked) draftSources.add(p.id)
        else draftSources.delete(p.id)
        updateSourceCount()
      }
      label.append(input, el('span', p.name))
      if (defaultSources.includes(p.id)) label.append(el('small', '默认'))
      return label
    }),
  )
  updateSourceCount()
  sourcesPanel.showModal()
  sourcesPanel.scrollTop = 0
}
$('#source-close').onclick = $('#source-cancel').onclick = () => sourcesPanel.close()
$('#source-defaults').onclick = () => {
  draftSources = new Set(defaultSources)
  for (const input of sourceChoices.elements) input.checked = draftSources.has(input.value)
  updateSourceCount()
}
sourcesPanel.oncancel = (e) => {
  if (sourceChoices.disabled) e.preventDefault()
}
saveSources.onclick = async () => {
  if (!draftSources.size || sourceChoices.disabled) return
  const message = $('#source-error')
  message.hidden = true
  const lock = (busy) => {
    sourceChoices.disabled = busy
    for (const button of sourcesPanel.querySelectorAll('button')) button.disabled = busy
    saveSources.textContent = busy ? '保存中…' : '保存音源'
  }
  lock(true)
  try {
    const res = await fetch('api/v1/sources', {
      method: 'POST',
      headers: { 'X-Music-Client': document.body.dataset.client, 'Content-Type': 'application/json' },
      body: JSON.stringify({ sources: [...draftSources] }),
      signal: AbortSignal.timeout(8000),
      redirect: 'error',
    })
    const body = await res.json()
    if (!res.ok || body.code !== 200) throw Error(body.msg || '保存失败，请重试')
    enabledSources = body.data.enabled_sources
  } catch (e) {
    message.textContent = e.name === 'TimeoutError' ? '保存超时，请重试' : e.message
    message.hidden = false
    return
  } finally {
    lock(false)
  }
  sourcesPanel.close()
  lastBrowse = null
  const activate = pendingSource && enabledSources.includes(pendingSource)
  selectSource(activate ? pendingSource : selectedSource)
  if (activate && afterSourceSave) afterSourceSave()
  else if (!$('#browse').hidden && current?.route !== 'music/resolve') refreshSource()
}
