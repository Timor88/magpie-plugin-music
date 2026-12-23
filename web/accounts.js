// QR and browser sign-in use opaque local handles. Provider credentials
// and pending sessions are never persisted by the web page.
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
    soda: ['汽水音乐', '汽', 'Cookie'],
    spotify: ['Spotify', 'S', 'OAuth 访问令牌'],
  }
  const states = {
    off: '未登录',
    denied: '权限不足 · 请更新凭据',
    invalid: '凭据不可用 · 请重新保存',
    unsaved: '刷新结果未保存 · 请解锁钥匙串后重试',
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
  const webStates = {
    off: '未登录 · 无需 Client ID',
    opening: '正在打开 Spotify 官网…',
    checking: '正在验证网页会话…',
    waiting: '请在内嵌窗口完成登录',
    form: '请在内嵌窗口完成登录',
    verified: '网页已登录 · 自动检查会话',
    expired: '网页未登录 · 请重新登录',
    error: '窗口加载失败 · 请重试或使用官方 OAuth',
    unknown: '暂时无法确认网页登录状态',
    clearing: '正在清除网页会话…',
  }
  const webPath = '/spotify/web'
  async function showWeb() {
    const at = epoch
    await api(webPath + '/show', {})
    if (panel.open && at === epoch) await list()
  }
  // The primary personal-library control opens Spotify's own view when
  // there's no API grant. Never send website credentials to a music route.
  window.openSpotifyPersonal = async () => {
    const account = (await api()).find((item) => item.source === 'spotify')
    if (!account?.web || !['off', 'locked', 'expired', 'invalid', 'denied'].includes(account.state))
      return false
    if (account.web.state === 'off') $('#accounts').click()
    else await showWeb()
    return true
  }
  function clearWeb() {
    reset()
    setPanelTitle(panel, '退出 Spotify 网页登录？')
    body.append(
      el('p', '将关闭内嵌窗口并清除这个窗口的全部网站数据。系统浏览器和已保存的 OAuth 授权不受影响。'),
      button('取消', list),
      button(
        '退出网页并清除数据',
        async () => {
          await api(webPath + '/clear', {})
          await list()
        },
        'accent-btn',
      ),
    )
  }
  function watchWeb(account, at) {
    const web = account?.web
    if (!web || !(web.open || ['checking', 'opening', 'clearing'].includes(web.state))) return
    timer = setTimeout(
      async () => {
        if (at !== epoch) return
        try {
          const updated = await api(webPath)
          if (at !== epoch) return
          if (web.state !== updated.state || web.open !== updated.open) {
            account.web = updated
            body
              .querySelector('.account-icon.spotify')
              ?.closest('.account-row')
              ?.replaceWith(row(account))
          }
          watchWeb(account, at)
        } catch {
          if (at === epoch) message.textContent = '暂时无法更新 Spotify 网页状态，请重新打开账号管理。'
        }
      },
      web.state === 'verified' ? 5000 : 1500,
    )
  }
  function row(info) {
    const s = info.source
    const [name, letter] = items[s]
    const wrap = el('div', null, 'account-row')
    const desc = el('div', null, 'account-details')
    const active = !['off', 'locked'].includes(info.state)
    let text = states[info.state]
    const manual = ['spotify', 'soda'].includes(s)
    if (manual && info.state === 'off')
      text = s === 'soda' ? 'Cookie 登录 · 暂不支持扫码' : '未登录 · 支持浏览器授权'
    if (info.auto_refresh) text += ' · 自动刷新'
    if (info.web) {
      if (active) text = 'API · ' + text
      else text = webStates[info.web.state] || webStates.unknown
    }
    if (active && !manual) {
      if (info.vip === true) text += s === 'qq' ? ' · 会员音质可用' : ' · 会员'
      else if (info.vip === false) text += ' · 未检测到会员权益'
      else text += ' · 会员状态未知'
    }
    desc.append(el('strong', name), el('div', text, 'meta'))
    const actions = el('div', null, 'account-actions')
    if (info.web) {
      const web = info.web
      if (active) desc.append(el('div', webStates[web.state] || webStates.unknown, 'meta'))
      const show = button(
        web.state === 'verified' ? '网页歌单' : web.open ? '返回登录窗口' : '内嵌登录',
        showWeb,
        'accent-btn',
      )
      show.disabled = web.state === 'clearing'
      actions.append(show)
      if (web.state !== 'off' && web.state !== 'clearing') {
        if (web.open)
          actions.append(
            button('关闭窗口', async () => {
              await api(webPath + '/close', {})
              await list()
            }),
          )
        if (!web.open && !['checking', 'opening'].includes(web.state))
          actions.append(
            button('检测网页', async () => {
              await api(webPath + '/check', {})
              await list()
            }),
          )
        actions.append(button('退出网页', clearWeb))
      }
    }
    if (active) {
      if (s !== 'bilibili' && !['expired', 'invalid', 'denied', 'unsaved'].includes(info.state)) {
        actions.append(
          button(
            '我的歌单',
            () => {
              panel.close()
              openPersonal(s)
            },
            'accent-btn',
          ),
        )
        const grant = button(info.shared ? '撤销 MCP' : '授权 MCP', async () => {
          if (!info.shared) return confirmShare(s)
          const checked = await api('/' + s + '/share', { enabled: false })
          if (info.web) await list()
          else wrap.replaceWith(row(checked))
          message.textContent = '已撤销 ' + name + ' 个人歌单访问权限。'
        })
        if (info.shared) desc.append(el('div', 'MCP 可读取个人歌单', 'meta'))
        actions.append(grant)
      }
      if (info.state !== 'invalid')
        actions.append(
          button('检测', async (b) => {
            b.textContent = '检测中…'
            try {
              const checked = await api('/' + s + '/check', {})
              if (info.web) await list()
              else wrap.replaceWith(row(checked))
            } finally {
              b.textContent = '检测'
            }
          }),
        )
      if (s === 'spotify') actions.append(button('重新授权', () => spotifySetup(true), 'accent-btn'))
      if (manual) actions.append(button('更新凭据', () => connect(s, info)))
      actions.append(button(info.web ? '退出 API' : '退出', () => confirmLogout(s)))
    } else if (info.state === 'locked') {
      actions.append(el('span', '请解锁后重启插件', 'meta'))
    } else if (s === 'spotify') {
      actions.append(
        button('官方 OAuth', () => spotifySetup(false), info.web ? '' : 'accent-btn'),
        button('手动登录', () => connect(s)),
      )
    } else if (manual) actions.append(button('手动登录', () => connect(s), 'accent-btn'))
    else if (s === 'qq') {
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
    setPanelTitle(panel, '账号管理')
    body.append(el('p', '正在读取本机状态…', 'meta'))
    try {
      const accounts = await api()
      if (at !== epoch) return
      body.replaceChildren(...accounts.map(row))
      const spotify = accounts.find((item) => item.source === 'spotify')
      watchWeb(spotify, at)
      body.append(
        el(
          'p',
          (spotify?.web ? 'Spotify 网页会话独立保存。Music 和 MCP 读取私人歌单需另行授权 API。' : '') +
            '扫码和 API 凭据存入钥匙串。重启后 MCP 授权关闭。',
          'hint account-note',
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
  function confirmShare(s) {
    reset()
    setPanelTitle(panel, '允许 MCP 读取' + items[s][0] + '歌单？')
    body.append(
      el(
        'p',
        '本机所有可使用 Music 工具的智能体都能读取该账号的歌单名称、ID 和曲目。不会返回登录凭据。可随时撤销，退出账号或重启插件后自动关闭。',
      ),
      button('取消', list),
      button(
        '允许读取',
        async () => {
          await api('/' + s + '/share', { enabled: true })
          await list()
        },
        'accent-btn',
      ),
    )
  }
  function clearLibrary(s) {
    const root = previous || current
    if ((lastBrowse?.previous || lastBrowse?.current)?.route === 'playlist/user') lastBrowse = null
    if (root?.route === 'playlist/user' && root.params.source === s) {
      load({ route: 'prompt', kind: 'song', title: '发现音乐' })
    }
  }
  async function spotifySetup(replacing) {
    const at = reset()
    setPanelTitle(panel, 'Spotify 官方 OAuth')
    const back = button('返回账号列表', list)
    body.append(el('p', '正在读取应用配置…', 'hint'), back)
    let config
    try {
      config = await api('/spotify/oauth')
    } catch (e) {
      if (at === epoch) body.replaceChildren(el('p', e.message), back)
      return
    }
    if (at !== epoch) return
    const fields = el('div', null, 'manual-fields oauth-fields')
    const open = button(
      '打开 Spotify 开发者后台',
      () => api('/spotify/oauth/dashboard', {}),
      'accent-btn',
    )
    const uri = el('input', null, 'session-value'),
      client = el('input', null, 'session-value')
    uri.value = config.redirect_uri
    uri.readOnly = true
    uri.id = 'spotify-redirect'
    uri.onclick = () => uri.select()
    client.id = 'spotify-client'
    client.value = config.client_id
    client.autocomplete = 'off'
    client.spellcheck = false
    client.placeholder = '粘贴 32 位 Client ID'
    const redirectLabel = el('label', '回调地址（Redirect URI）')
    redirectLabel.append(uri)
    const copy = button('复制回调地址', async (b) => {
      uri.focus()
      uri.select()
      try {
        if (!document.execCommand('copy')) await navigator.clipboard.writeText(uri.value)
        if (at === epoch) b.textContent = '已复制回调地址'
      } catch {
        if (at === epoch) message.textContent = '已选中回调地址，请按 ⌘C 复制。'
      }
    })
    const clientLabel = el('label', 'Client ID（应用编号）')
    clientLabel.append(client)
    const instruction = el(
      'p',
      '首次使用需要 Spotify Premium。在开发者后台点「Create app」或打开已有应用，将下面的地址添加到 Redirect URIs 并保存。',
      'hint',
    )
    fields.append(
      instruction,
      open,
      redirectLabel,
      copy,
      clientLabel,
      el('p', '在应用概览页复制公开的 Client ID。请勿填写 Client Secret、令牌或账号密码。', 'hint'),
      el(
        'p',
        '仅申请读取私人歌单的权限。授权成功后，令牌保存在本机钥匙串并按需刷新。' +
          (replacing ? '新账号将替换旧账号，原 MCP 授权会撤销。' : 'MCP 默认无法读取个人歌单。'),
        'hint account-note',
      ),
    )
    const start = button(
      '登录 Spotify',
      async () => {
        const id = client.value.trim()
        if (!/^[A-Za-z0-9]{32}$/.test(id)) {
          client.focus()
          throw Error('请填写应用的 32 位 Client ID')
        }
        client.disabled = open.disabled = true
        let session
        try {
          session = await api('/spotify/oauth/start', { client_id: id })
        } finally {
          client.disabled = open.disabled = false
        }
        if (at !== epoch) {
          api('/spotify/oauth/cancel', { id: session.id }).catch(() => {})
          return
        }
        spotifyWaiting(session, replacing)
      },
      'primary',
    )
    client.onkeydown = (e) => {
      if (e.key === 'Enter' && !e.isComposing) start.click()
    }
    body.replaceChildren(fields, back, start)
    if (!client.value) client.focus()
    else start.focus()
  }
  function spotifyWaiting(session, replacing) {
    const at = reset()
    const source = 'spotify/oauth'
    activeSession = { source, id: session.id }
    const status = el('p', '请在系统浏览器中登录 Spotify 并同意授权。完成后将自动返回。')
    status.setAttribute('role', 'status')
    const expires = Date.now() + session.expires_in * 1000
    const counter = el('p', '', 'hint')
    body.append(
      status,
      counter,
      button('取消授权', list),
      button('重新配置', () => spotifySetup(replacing)),
    )
    const update = () => {
      const seconds = Math.max(0, Math.ceil((expires - Date.now()) / 1000))
      counter.textContent = '授权剩余时间 ' + time(seconds) + '，请保持此窗口打开。'
      if (!seconds) end('授权已过期，请重新登录。')
    }
    function end(text) {
      clearInterval(clock)
      clearTimeout(timer)
      status.textContent = text
      counter.textContent = ''
    }
    const messages = {
      expired: '授权已过期，请重新登录。',
      cancelled: '已取消授权，原有账号未更改。',
      denied: '应用或权限无效，请核对 Client ID 和歌单读取授权。',
      unsaved: '钥匙串写入失败，原有账号未更改。请解锁后重试。',
      invalid: '授权回调无效，请重新登录。',
      unknown: '未能完成令牌交换，请检查网络和回调地址后重试。',
    }
    async function poll() {
      try {
        const { status: state } = await api('/spotify/oauth/poll', { id: session.id })
        if (at !== epoch) return
        if (state === 'saved') {
          activeSession = undefined
          clearLibrary('spotify')
          await list()
          if (panel.open && epoch === at + 1)
            message.textContent = 'Spotify 授权成功，已保存到钥匙串。点击「检测」可验证歌单权限。'
          return
        }
        if (messages[state]) return end(messages[state])
        if (state === 'exchanging') status.textContent = '正在完成授权并保存登录凭据…'
      } catch (e) {
        if (at === epoch) end(e.message)
        return
      }
      if (Date.now() < expires) timer = setTimeout(poll, 1200)
    }
    update()
    clock = setInterval(update, 1000)
    timer = setTimeout(poll, 750)
  }
  function connect(s, info) {
    const at = reset()
    setPanelTitle(panel, items[s][0] + ' · ' + (info ? '更新凭据' : '手动登录'))
    const fields = el('div', null, 'manual-fields')
    const mode = el('select')
    const spotify = s === 'spotify'
    if (spotify) {
      const label = el('label', '登录方式')
      mode.add(new Option('访问令牌', 'access'))
      mode.add(new Option('自动刷新', 'refresh'))
      mode.value = info?.auto_refresh ? 'refresh' : 'access'
      label.append(mode)
      label.className = 'manual-mode'
      body.append(label)
    }
    function field(key, title, placeholder) {
      const label = el('label', title)
      const input = el('input')
      input.type = 'password'
      input.name = key
      input.className = 'session-value'
      input.autocomplete = 'off'
      input.spellcheck = false
      input.placeholder = placeholder
      input.maxLength =
        key === 'client_id' ? 256 : key === 'client_secret' ? 512 : spotify ? 8192 : 16384
      label.append(input)
      fields.append(label)
    }
    function draw() {
      fields.replaceChildren()
      if (!spotify) {
        field('credential', '汽水音乐 Cookie', 'sessionid=…')
        fields.append(el('p', '只保留会话字段，失效后需手动更新。', 'hint'))
      } else if (mode.value === 'refresh') {
        field('refresh_token', 'Refresh Token', '刷新令牌')
        field('client_id', 'Client ID', '签发该令牌的应用 ID')
        field('client_secret', 'Client Secret（PKCE 留空）', '仅授权码模式需要')
        fields.append(
          el('p', '检测或读取歌单时自动获取访问令牌。需要 playlist-read-private 权限。', 'hint'),
        )
      } else {
        field('credential', 'Access Token', 'OAuth 访问令牌')
        fields.append(
          el('p', '需要 playlist-read-private 权限。令牌失效后需手动更新，或改用自动刷新。', 'hint'),
        )
      }
      message.textContent = ''
    }
    mode.onchange = draw
    draw()
    body.append(
      fields,
      el(
        'p',
        info
          ? '保存会替换原凭据并撤销该平台的 MCP 授权。原凭据不会回显。'
          : '仅用于个人歌单和登录检测，保存在本机钥匙串。请勿将凭据发给智能体。',
        'hint account-note',
      ),
      button('取消', list),
      button(
        '保存凭据',
        async () => {
          const payload = {}
          for (const input of fields.querySelectorAll('input')) {
            payload[input.name] = input.value.trim()
            if (!payload[input.name] && input.name !== 'client_secret') {
              input.focus()
              throw Error('请填写' + input.parentElement.firstChild.textContent)
            }
          }
          for (const input of fields.querySelectorAll('input')) input.value = ''
          await api('/' + s + '/manual', payload)
          clearLibrary(s)
          if (at !== epoch) return
          await list()
          if (panel.open) message.textContent = items[s][0] + ' 已保存到钥匙串。点击「检测」验证登录。'
        },
        'accent-btn',
      ),
    )
    fields.querySelector('input').focus()
  }
  function confirmLogout(s) {
    reset()
    setPanelTitle(panel, s === 'spotify' ? '退出 Spotify API 授权？' : '退出' + items[s][0] + '？')
    body.append(
      el('p', '将移除本机钥匙串中该平台的登录凭据并撤销个人歌单授权。手机端登录和已下载文件不受影响。'),
      button('取消', list),
      button(
        '退出本机账号',
        async () => {
          await api('/' + s + '/logout', {})
          clearLibrary(s)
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
    setPanelTitle(panel, name + '登录')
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
      el('p', '请核对手机上的平台和账号后再确认，勿分享二维码。', 'hint account-note'),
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
  panel.onclose = () => {
    // A hash link can reopen the dialog before the queued close event.
    if (!panel.open) reset()
  }
  window.addEventListener('pagehide', reset)
  async function fromLink() {
    const method = location.hash.match(/^#login\/(netease|qq|qq_wx|kugou|bilibili)$/)?.[1]
    if (!method) return
    if (!panel.open) panel.showModal()
    const at = reset()
    try {
      const source = method === 'qq_wx' ? 'qq' : method
      const info = (await api()).find((row) => row.source === source)
      if (at !== epoch) return
      if (info?.state === 'off' || info?.state === 'expired') return login(method)
      await list()
      message.textContent = '请先检查该账号状态，如需更换账号请先退出。'
    } catch (e) {
      if (at === epoch) message.textContent = e.message
    }
  }
  window.addEventListener('hashchange', fromLink)
  fromLink()
})()
