// The page receives only a short-lived local handle and a QR image.
// Neither provider credentials nor login sessions go into browser storage.
;(() => {
  const panel = $('#account-panel')
  const body = $('#account-body')
  const message = $('#account-message')
  const items = {
    netease: ['网易云音乐', '云', '网易云音乐'],
    qq: ['QQ 音乐', 'Q', '手机 QQ'],
    qq_wx: ['QQ 音乐', 'Q', '微信'],
    kugou: ['酷狗音乐', 'K', '酷狗音乐'],
    bilibili: ['哔哩哔哩', 'B', '哔哩哔哩'],
  }
  const states = {
    off: '未登录',
    saved: '已保存 · 待验证',
    authorized: '已扫码授权',
    verified: '登录有效',
    expired: '登录已过期',
    unknown: '已保存 · 有效性待确认',
    locked: '钥匙串不可用',
  }
  let epoch = 0,
    activeSession,
    timer,
    clock,
    pending
  async function api(path = '', payload, signal) {
    const res = await fetch('api/v1/accounts' + path, {
      method: payload ? 'POST' : 'GET',
      headers: {
        'X-Music-Client': document.body.dataset.client,
        ...(payload ? { 'Content-Type': 'application/json' } : {}),
      },
      body: payload ? JSON.stringify(payload) : undefined,
      signal: signal
        ? AbortSignal.any([signal, AbortSignal.timeout(55000)])
        : AbortSignal.timeout(55000),
      redirect: 'error',
    })
    const result = await res.json()
    if (!res.ok) throw Error(result.msg || '账号服务暂时不可用')
    return result.data
  }
  function reset() {
    epoch++
    clearTimeout(timer)
    clearInterval(clock)
    pending?.abort()
    pending = undefined
    if (activeSession) {
      const { source, id } = activeSession
      activeSession = undefined
      api('/' + source + '/cancel', { id }).catch(() => {})
    }
    message.textContent = ''
    body.replaceChildren()
    return epoch
  }
  function button(label, run, style = '') {
    const b = el('button', label, style)
    b.onclick = async () => {
      b.disabled = true
      message.textContent = ''
      const at = epoch
      try {
        await run(b)
      } catch (e) {
        if (at === epoch) message.textContent = e.message
      } finally {
        b.disabled = false
      }
    }
    return b
  }
  function row(info) {
    const s = info.source
    const [name, letter] = items[s]
    const wrap = el('div', null, 'account-row')
    const desc = el('div', null, 'account-details')
    const active = !['off', 'locked'].includes(info.state)
    let text = states[info.state]
    if (active) {
      if (info.vip === true) text += s === 'qq' ? ' · 会员音质可用' : ' · 会员'
      else if (info.vip === false) text += ' · 未检测到会员权益'
      else text += ' · 会员状态未知'
    }
    desc.append(el('strong', name), el('div', text, 'meta'))
    const actions = el('div', null, 'account-actions')
    if (active) {
      actions.append(
        button('检测', async (b) => {
          b.textContent = '检测中…'
          try {
            const checked = await api('/' + s + '/check', {})
            wrap.replaceWith(row(checked))
          } finally {
            b.textContent = '检测'
          }
        }),
        button('退出', () => confirmLogout(s)),
      )
    } else if (info.state === 'locked') {
      actions.append(el('span', '请解锁后重启插件', 'meta'))
    } else if (s === 'qq') {
      actions.append(
        button('QQ 扫码', () => login('qq'), 'accent-btn'),
        button('微信扫码', () => login('qq_wx'), 'accent-btn'),
      )
    } else actions.append(button('扫码登录', () => login(s), 'accent-btn'))
    wrap.append(el('span', letter, 'account-icon ' + s), desc, actions)
    return wrap
  }
  async function list() {
    const at = reset()
    $('#account-title').textContent = '账号管理'
    body.append(el('p', '正在读取本机状态…', 'meta'))
    try {
      const accounts = await api()
      if (at !== epoch) return
      body.replaceChildren(...accounts.map(row))
      body.append(
        el(
          'p',
          '登录凭据保存在本机钥匙串。使用「检测」查询会员权益，QQ 音乐和酷狗的检测结果仅供参考。',
          'account-note',
        ),
      )
    } catch (e) {
      if (at !== epoch) return
      body.replaceChildren(
        el('p', '无法读取账号状态，请刷新 Music。'),
        button('刷新页面', () => location.reload()),
      )
    }
  }
  function confirmLogout(s) {
    reset()
    $('#account-title').textContent = '退出' + items[s][0] + '？'
    body.append(
      el('p', '将移除本机钥匙串中该平台的登录凭据。手机端登录和已下载文件不受影响。'),
      button('取消', list),
      button(
        '退出本机账号',
        async () => {
          await api('/' + s + '/logout', {})
          await list()
        },
        'accent-btn',
      ),
    )
  }
  async function login(method) {
    const at = reset()
    const source = method === 'qq_wx' ? 'qq' : method
    const [name, , app] = items[method]
    $('#account-title').textContent = name + '登录'
    const box = el('div', null, 'qr-box')
    const image = el('div', '正在获取二维码…', 'qr-image')
    const status = el('strong', '请使用' + app + '扫码')
    status.setAttribute('role', 'status')
    const ttl = el('div', '', 'meta')
    const retry = button('刷新二维码', () => login(method), 'accent-btn')
    retry.hidden = true
    const back = button('返回账号列表', list)
    box.append(
      image,
      status,
      ttl,
      el('p', '请核对手机上的平台和账号后再确认，勿分享二维码。', 'account-note'),
      back,
      retry,
    )
    body.append(box)
    pending = new AbortController()
    const signal = pending.signal
    function end(text) {
      clearInterval(clock)
      clearTimeout(timer)
      pending?.abort()
      image.replaceChildren(el('span', '↻'))
      status.textContent = text
      ttl.textContent = ''
      retry.hidden = false
    }
    let session
    try {
      session = await api('/' + source + '/start', { method }, signal)
    } catch (e) {
      if (at === epoch) end(e.message)
      return
    }
    if (at !== epoch) return
    activeSession = { source, id: session.id }
    const img = el('img')
    img.alt = name + '登录二维码'
    img.src = session.image
    image.replaceChildren(img)
    const tick = () => {
      const left = Math.max(0, session.expires - Math.floor(Date.now() / 1000))
      if (!left) end('二维码已过期')
      else ttl.textContent = '剩余 ' + Math.floor(left / 60) + ':' + String(left % 60).padStart(2, '0')
    }
    clock = setInterval(tick, 1000)
    tick()
    let errors = 0
    async function poll() {
      if (at !== epoch || signal.aborted) return
      try {
        const r = await api('/' + source + '/poll', { id: session.id }, signal)
        if (at !== epoch || signal.aborted) return
        errors = 0
        if (r.status === 'success') {
          activeSession = undefined
          await list()
          if (panel.open) message.textContent = name + '已登录，点击「检测」可查询会员状态。'
          return
        }
        if (r.status === 'expired') return end('二维码已过期')
        if (r.status === 'failed') return end('登录未完成，请刷新二维码')
        status.textContent = r.status === 'scanned' ? '已扫码，请在手机上确认' : '请使用' + app + '扫码'
      } catch (e) {
        if (at !== epoch || signal.aborted) return
        if (++errors >= 3 || e.message.includes('钥匙串') || e.message.includes('登录信息'))
          return end(e.message)
        status.textContent = '正在重试连接…'
      }
      timer = setTimeout(poll, 2500)
    }
    timer = setTimeout(poll, 1800)
  }
  $('#accounts').onclick = () => {
    panel.showModal()
    list()
  }
  $('#leave-accounts').onclick = () => panel.close()
  panel.onclose = reset
  window.addEventListener('pagehide', reset)
})()
