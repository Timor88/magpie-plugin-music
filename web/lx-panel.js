;(() => {
  const panel = $('#lx-panel')
  const msg = $('#lx-message')
  const link = $('#lx-url')
  const providers = { wy: '网易云音乐', tx: 'QQ 音乐', kw: '酷我音乐', kg: '酷狗音乐', mg: '咪咕音乐' }
  const inputs = {}
  let state,
    epoch = 0
  for (const [key, name] of Object.entries(providers)) {
    const label = el('label')
    const box = (inputs[key] = el('input'))
    box.type = 'checkbox'
    label.append(box, name)
    $('#lx-providers').append(label)
  }
  async function api(data, path = '') {
    const res = await fetch('/api/v1/lx' + path, {
      method: data ? 'POST' : 'GET',
      headers: {
        'X-Music-Client': document.body.dataset.client,
        ...(data && { 'Content-Type': 'application/json' }),
      },
      body: data && JSON.stringify(data),
      redirect: 'error',
      signal: AbortSignal.timeout(8500),
    })
    const json = await res.json()
    if (!res.ok) throw Error(json.msg || '请刷新 Music 后重试')
    return json.data
  }
  function controls() {
    const changed =
      state && Object.keys(inputs).some((k) => inputs[k].checked !== state.sources.includes(k))
    $('#lx-copy').disabled = $('#lx-download').disabled = !state || !state.sources.length || changed
    $('#lx-save').disabled = !state || (!changed && $('#lx-fallback').checked === state.fallback)
    $('#lx-state').textContent = !state
      ? ''
      : changed
        ? '请先保存更改'
        : state.sources.length
          ? '本机可用 · ' + state.sources.length + ' 个平台'
          : '全部已停用'
  }
  $('#lx-choices').onchange = () => {
    msg.textContent = ''
    controls()
  }
  $('#lx').onclick = async () => {
    const at = ++epoch
    state = null
    link.value = ''
    $('#lx-choices').disabled = true
    msg.textContent = '正在读取音源设置…'
    controls()
    panel.showModal()
    try {
      const info = await api()
      if (at !== epoch) return
      state = info.options
      link.value = info.url
      for (const k in inputs) inputs[k].checked = state.sources.includes(k)
      $('#lx-fallback').checked = state.fallback
      $('#lx-choices').disabled = false
      controls()
      msg.textContent = ''
    } catch (e) {
      msg.textContent = e.message
    }
  }
  link.onclick = () => link.select()
  $('#lx-copy').onclick = async () => {
    link.focus()
    link.select()
    try {
      if (!document.execCommand('copy')) await navigator.clipboard.writeText(link.value)
      msg.textContent = '已复制在线导入地址'
    } catch {
      msg.textContent = '地址已选中，请按 ⌘C 或 Ctrl+C 复制'
    }
  }
  $('#lx-save').onclick = async () => {
    $('#lx-save').disabled = $('#lx-choices').disabled = true
    const sources = Object.keys(inputs).filter((k) => inputs[k].checked)
    try {
      state = await api({ sources, fallback: $('#lx-fallback').checked })
      msg.textContent = sources.length
        ? '已保存。若更改了平台，请重新导入脚本。'
        : '已停用全部洛雪音源。'
    } catch (e) {
      msg.textContent = e.message
    } finally {
      $('#lx-choices').disabled = false
      controls()
    }
  }
  $('#lx-download').onclick = async () => {
    $('#lx-download').disabled = true
    try {
      const file = await api({}, '/export')
      msg.textContent = '已保存到 ~/Downloads/' + file.name
    } catch (e) {
      msg.textContent = e.message
    } finally {
      controls()
    }
  }
  $('#leave-lx').onclick = $('#lx-cancel').onclick = () => panel.close()
})()
