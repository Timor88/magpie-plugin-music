;(() => {
  const panel = $('#settings-panel')
  const form = $('#music-options')
  const fields = form.querySelector('fieldset')
  const message = $('#setting-message')
  const dir = $('#download-dir')
  const port = $('#service-port')
  const quality = $('#default-quality')
  const save = $('#save-settings')
  let state,
    saving = false,
    epoch = 0
  const note = (text, error = false) => {
    message.textContent = text
    message.classList.toggle('invalid', error)
  }
  function fill(options) {
    dir.value = options.downloadDir
    port.value = options.port
    quality.replaceChildren(
      ...Array.from($('#quality').options)
        .filter((o) => !o.dataset.extraQuality)
        .map((o) => new Option(o.text, o.value)),
    )
    quality.value = options.quality
  }
  function lock(busy) {
    saving = busy
    fields.disabled = save.disabled = $('#defaults').disabled = busy || !state?.editable
    $('#cancel-settings').disabled = $('#leave-settings').disabled = busy
    sourceSettings.disabled = busy || !enabledSources.length
    save.textContent = busy ? '保存中…' : '保存设置'
  }
  async function settings(data) {
    const res = await fetch('/api/v1/settings', {
      method: data ? 'POST' : 'GET',
      headers: {
        'X-Music-Client': document.body.dataset.client,
        ...(data && { 'Content-Type': 'application/json' }),
      },
      body: data && JSON.stringify(data),
      redirect: 'error',
      signal: AbortSignal.timeout(15000),
    })
    const reply = await res.json()
    if (!res.ok)
      throw Object.assign(Error(reply.msg || '无法读取配置，请刷新后重试'), { fromService: true })
    return reply.data
  }
  $('#settings').onclick = async () => {
    state = null
    const at = ++epoch
    dir.value = port.value = ''
    quality.replaceChildren()
    lock(false)
    note('正在读取设置…')
    $('#service-summary').textContent = '本地 API · ' + platforms.length + ' 个音乐平台'
    $('#service-address').textContent = location.origin + '/api/v1'
    panel.showModal()
    try {
      const data = await settings()
      if (at !== epoch || !panel.open) return
      state = data
      fill(state.options)
      lock(false)
      note(
        state.editable
          ? '保存后 Magpie 会重启插件。请等播放和下载结束后再保存。'
          : '仅查看。请从 Magpie 启动 Music，并确认已安装 Magpie 命令行工具。',
      )
    } catch (e) {
      note(e.fromService ? e.message : '读取失败，请刷新 Music 页面。', true)
    }
  }
  $('#defaults').onclick = () => {
    fill({ downloadDir: state.defaultDir, quality: 'auto', port: 1201 })
    note('已填入默认值，保存后生效。')
  }
  $('#cancel-settings').onclick = $('#leave-settings').onclick = () => panel.close()
  panel.oncancel = (e) => {
    if (saving) e.preventDefault()
  }
  async function reconnect(newPort) {
    note('正在等待 Music 重启并连接端口 ' + newPort + '…')
    const base = 'http://127.0.0.1:' + newPort
    for (let i = 0; i < 24; i++) {
      await new Promise((done) => setTimeout(done, 500))
      try {
        const reply = await fetch(base + '/healthz', {
          redirect: 'error',
          cache: 'no-store',
          credentials: 'omit',
          signal: AbortSignal.timeout(800),
        })
        const info = await reply.json()
        if (
          info.service === 'magpie-plugin-music' &&
          Number.isInteger(info.pid) &&
          info.pid !== state.pid
        ) {
          location.replace(base + '/?reconnected=' + info.pid)
          return
        }
      } catch {
        /* The host can release the old port before binding the new one. */
      }
    }
    lock(false)
    note('无法确认重启结果。请在 Magpie 中重新打开 Music，检查插件选项和端口。', true)
  }
  // Magpie allows scripts in its sandbox but blocks HTML form submission.
  fields.onkeydown = (e) => {
    if (e.key === 'Enter' && !e.isComposing && e.target.tagName === 'INPUT') save.click()
  }
  save.onclick = async () => {
    if (saving || !state?.editable) return
    const next = {
      downloadDir: dir.value.trim() || state.defaultDir,
      quality: quality.value,
      port: port.valueAsNumber,
    }
    if (!Number.isInteger(next.port) || next.port < 1024 || next.port > 65535) {
      note('请输入 1024 至 65535 之间的整数端口。', true)
      port.focus()
      return
    }
    lock(true)
    note('正在检查并保存设置…')
    try {
      const result = await settings(next)
      if (!result.restart) {
        lock(false)
        panel.close()
        notify('设置未更改')
        return
      }
    } catch (err) {
      if (err.fromService) {
        lock(false)
        note(err.message, true)
        return
      }
      // Magpie may stop the old child before it delivers the POST response.
    }
    await reconnect(next.port)
  }
  if (new URLSearchParams(location.search).has('reconnected')) {
    notify('Music 已重新连接')
    try {
      history.replaceState(null, '', location.pathname)
    } catch {}
  }
})()
