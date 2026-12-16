import { useEffect, useState } from 'react'
import QRCode from 'qrcode'
import { api, errText } from '../api.js'
import { MaxIcon } from '../components/ui.jsx'

export default function MaxPanel({ mx, toast, done }) {
  const [phone, setPhone] = useState('')
  const [qr, setQR] = useState('')
  const [rows, setRows] = useState(null)
  const [query, setQuery] = useState('')
  const [selected, setSelected] = useState([])
  const [error, setError] = useState('')
  useEffect(() => {
    let active = true
    setQR('')
    if (mx.qr) QRCode.toDataURL(mx.qr, { width: 460, margin: 3 })
      .then(url => { if (active) setQR(url) })
      .catch(() => setError('Не удалось показать QR-код'))
    return () => { active = false }
  }, [mx.qr])

  async function run(fn) {
    setError('')
    try { await fn() } catch (e) {
      const msg = errText(e)
      if (!msg.includes('context canceled')) setError(msg)
    }
  }
  function list(byPhone = false) {
    return run(async () => {
      setRows(null)
      setQuery('')
      setSelected([])
      const dialogs = byPhone ? await api.maxLoginPhone(phone.trim()) : await api.maxDialogs()
      setPhone('')
      setRows(dialogs)
    })
  }
  function add() {
    return run(async () => {
      const r = await api.maxImport(selected)
      toast(`MAX · чатов: ${r.chats}, новых сообщений: ${r.newMessages}`)
      done()
    })
  }
  function forget() {
    if (!window.confirm('Удалить сессию MAX с компьютера? Импортированные чаты останутся в CRM. Для полного отзыва доступа завершите сеанс в MAX на телефоне.')) return
    run(async () => { await api.maxForget(); setRows(null); setSelected([]) })
  }
  const filtered = rows?.filter(r => r.name.toLowerCase().includes(query.trim().toLowerCase()))
  return <section className="panel">
    <div className="panel-head">
      <div className="panel-ico max-icon"><MaxIcon size={24} /></div>
      <div><h2>MAX</h2><div className="hint">{mx.name || 'Личный аккаунт · только чтение'}</div></div>
      <span style={{ marginLeft: 'auto' }} className={'chip ' + (mx.saved ? 'chip-ok' : 'chip-muted')}>
        {mx.verifying ? 'Проверка' : mx.codeLength ? 'Введите код' : mx.passwordRequired ? 'Введите пароль' : mx.qr ? 'Ждёт QR' : mx.busy ? 'Загрузка…' : mx.saved ? 'Сессия сохранена' : 'Не подключён'}
      </span>
    </div>
    <p className="hint">В CRM сохранятся только выбранные личные диалоги. Текст загружается по запросу, вложения обозначаются в переписке. Подключение неофициальное, возможны ограничения MAX.</p>
    {error && <p role="alert" className="hint" style={{ color: 'var(--danger)' }}>{error}</p>}
    {mx.qr && <div>
      {qr && <img width="230" height="230" alt="QR-код для входа в MAX" src={qr} />}
      <p className="hint">Откройте раздел «Устройства» в MAX на телефоне и отсканируйте код. Не передавайте его другим людям.</p>
    </div>}
    {mx.verifying && <div className="max-actions">
      <p className="hint">Если проверка в браузере не открывается, перейдите на QR. Запрос кода по телефону будет отменён.</p>
      <button type="button" className="btn btn-primary" onClick={() => run(api.maxSwitchToQR)}>Перейти на QR</button>
      <button type="button" className="btn btn-sm" onClick={() => run(api.maxOpenVerification)}>Открыть проверку в браузере</button>
    </div>}
    {mx.codeLength > 0 && <form className="max-actions" onSubmit={e => {
      e.preventDefault()
      const code = e.currentTarget.elements.code.value
      e.currentTarget.reset()
      run(() => api.maxCode(code))
    }}>
      <label className="field" style={{ width: '100%' }}>
        <span>Код подтверждения MAX · {mx.codeLength} цифр</span>
        <input className="input mono" type="text" name="code" inputMode="numeric" autoComplete="one-time-code"
          required autoFocus pattern={`[0-9]{${mx.codeLength}}`} maxLength={mx.codeLength} />
      </label>
      <button className="btn btn-primary">Подтвердить код</button>
    </form>}
    {mx.passwordRequired && <form className="max-actions" onSubmit={e => {
      e.preventDefault()
      const password = e.currentTarget.elements.password.value
      e.currentTarget.reset()
      run(() => api.maxPassword(password))
    }}>
      <input className="input" name="password" type="password" autoComplete="off" required placeholder="Пароль двухфакторной защиты MAX" />
      <button className="btn btn-primary">Подтвердить вход</button>
    </form>}
    <div className="max-actions">
      {mx.busy ? <button className="btn" onClick={() => run(api.maxCancel)}>Отменить</button> : <>
        <button className="btn btn-primary" onClick={() => list()}>{mx.saved ? 'Выбрать чаты' : 'Войти в MAX по QR'}</button>
        {mx.saved && <button className="btn btn-sm" onClick={forget}>Удалить сессию</button>}
      </>}
    </div>
    {!mx.saved && !mx.busy && <form className="max-actions" style={{ borderTop: '1px solid var(--line-soft)', paddingTop: 18 }}
      onSubmit={e => { e.preventDefault(); list(true) }}>
      <label className="field" style={{ width: '100%' }}>
        <span>Или по номеру телефона</span>
        <input type="tel" className="input mono" placeholder="+7 900 000 00 00" autoComplete="tel" required maxLength={28}
          value={phone} onChange={e => setPhone(e.target.value)} />
      </label>
      <button type="submit" className="btn" disabled={!/^[+]?[1-9][0-9]{6,14}$/.test(phone.replace(/[\s()-]/g, ''))}>Получить код</button>
    </form>}
    {rows && mx.saved && <>
      <input type="search" className="input" placeholder="Поиск по имени в MAX" value={query} onChange={e => setQuery(e.target.value)} />
      <div className="max-list">
        {!filtered.length && <span className="hint">Диалоги не найдены</span>}
        {filtered.map(r => <label className="check" key={r.key}>
          <input type="checkbox" disabled={mx.busy} checked={selected.includes(r.key)}
            onChange={e => setSelected(e.target.checked ? [...selected, r.key] : selected.filter(k => k !== r.key))} />
          <span>{r.name}</span>{r.inCrm && <small className="hint">В CRM</small>}
        </label>)}
      </div>
      <button className="btn btn-primary" disabled={mx.busy || !selected.length} onClick={add}>Загрузить в CRM · {selected.length}</button>
    </>}
  </section>
}
