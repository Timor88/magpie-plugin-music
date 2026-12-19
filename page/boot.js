async function openMusic() {
  let port = 1201
  try {
    await window.magpie?.ready
    const options = await window.magpie?.options?.get?.()
    const value = Number(options?.port)
    if (Number.isInteger(value) && value > 0 && value <= 65535) port = value
  } catch {
    /* Older bridges use the default port. */
  }
  const target = window.magpie?.service || 'http://127.0.0.1:' + port + '/'
  const retry = document.querySelector('button')
  retry.onclick = () => location.reload()
  setTimeout(() => {
    document.querySelector('p').textContent = '连接失败，请检查插件日志或端口 ' + port + ' 是否被占用。'
    retry.hidden = false
  }, 5000)
  setTimeout(() => location.replace(target), 1600)
}
openMusic()
