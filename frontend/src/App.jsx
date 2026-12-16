import { useCallback, useEffect, useRef, useState } from 'react'
import { api, on, isDemo, errText, pluginOn } from './api.js'
import { Icon, MaxIcon, MailIcon, TgIcon, WaIcon } from './components/ui.jsx'
import Pipeline from './pages/Pipeline.jsx'
import Chats from './pages/Chats.jsx'
import Broadcast from './pages/Broadcast.jsx'
import Connect from './pages/Connect.jsx'
import Settings from './pages/Settings.jsx'
import Receipts from './pages/Receipts.jsx'
import Notify from './pages/Notify.jsx'
import Search from './components/Search.jsx'

const NAV = [
  { id: 'pipeline', label: 'Воронка', icon: 'board' },
  { id: 'chats', label: 'Диалоги', icon: 'chat' },
  { id: 'broadcast', label: 'Рассылки', icon: 'send' },
  { id: 'connect', label: 'Подключения', icon: 'link' },
  { id: 'settings', label: 'Настройки', icon: 'settings' },
]

// страницы плагинов: пункт меню появляется, только когда плагин включён и работает
const PLUGIN_NAV = [
  { id: 'cheki', plugin: 'cheki', label: 'Чеки', icon: 'receipt' },
  { id: 'notify', plugin: 'notify', label: 'Уведомления', icon: 'bell' },
]

export default function App() {
  const [page, setPage] = useState('pipeline')
  const [openChat, setOpenChat] = useState(null)
  const [chats, setChats] = useState([])
  const [tg, setTg] = useState({ state: 'no_keys' })
  const [mx, setMx] = useState({})
  const [wa, setWa] = useState({ state: 'off' })
  const [settings, setSettings] = useState(null)
  const [plugins, setPlugins] = useState(null)
  const [toasts, setToasts] = useState([])
  const [searchOpen, setSearchOpen] = useState(false)
  const [chatFocus, setChatFocus] = useState(null) // { chatId, msgId, n } — прокрутить переписку к сообщению
  const [receiptFocus, setReceiptFocus] = useState(null) // { id, chatId, view, n } — показать чек в «Чеках»
  const [settingsTab, setSettingsTab] = useState(null)
  const tid = useRef(0)

  const toast = useCallback((text, kind = 'ok') => {
    const id = ++tid.current
    setToasts((t) => [...t, { id, text, kind }])
    setTimeout(() => setToasts((t) => t.filter((x) => x.id !== id)), kind === 'err' ? 6000 : 3500)
  }, [])

  const reload = useCallback(() => api.chats().then(setChats).catch((e) => toast(errText(e), 'err')), [toast])
  const reloadSettings = useCallback(() => api.settings().then(setSettings), [])

  // файл, брошенный мимо окна диалога, не должен открываться вместо приложения
  useEffect(() => {
    const stop = (e) => { if (e.dataTransfer?.types?.includes('Files')) e.preventDefault() }
    window.addEventListener('dragover', stop)
    window.addEventListener('drop', stop)
    return () => { window.removeEventListener('dragover', stop); window.removeEventListener('drop', stop) }
  }, [])

  useEffect(() => {
    reload()
    reloadSettings()
    api.tgStatus().then(setTg)
    api.maxStatus().then(setMx)
    api.waStatus().then(setWa)
    api.plugins().then(setPlugins).catch(() => {})
    const offs = [
      on('plugins:changed', setPlugins),
      on('tg:status', setTg),
      on('wa:status', setWa),
      on('max:status', setMx),
      on('chats:changed', reload),
      on('sync:warn', (m) => toast(m, 'err')),
      on('sync:done', (r) => r?.newMessages && toast(`Подтянуто новых сообщений: ${r.newMessages}`)),
      on('sync:suggest', () => toast('Было много обновлений — нажмите «Синхронизировать»')),
    ]
    return () => offs.forEach((off) => off && off())
  }, [reload, reloadSettings, toast])

  // плагин «Уведомления»: CRM знает, смотрит ли пользователь сейчас в окно
  useEffect(() => {
    const tell = () => api.setWindowActive(document.hasFocus() && !document.hidden).catch(() => {})
    tell()
    window.addEventListener('focus', tell)
    window.addEventListener('blur', tell)
    document.addEventListener('visibilitychange', tell)
    return () => { window.removeEventListener('focus', tell); window.removeEventListener('blur', tell); document.removeEventListener('visibilitychange', tell) }
  }, [])

  // поиск по всему: Ctrl+K (⌘K) на любой странице, в любой раскладке
  useEffect(() => {
    const onKey = (e) => {
      if ((e.ctrlKey || e.metaKey) && !e.altKey && (e.code === 'KeyK' || e.key === 'k' || e.key === 'л')) {
        e.preventDefault()
        setSearchOpen((v) => !v)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  // когда ещё ничего не подключено — сразу на экран подключения
  useEffect(() => {
    if (settings && !settings.tgFolderId && chats.length === 0) setPage('connect')
  }, [settings]) // eslint-disable-line react-hooks/exhaustive-deps

  const pluginNav = PLUGIN_NAV.filter((n) => pluginOn(plugins, n.plugin))
  // плагин выключили, пока была открыта его страница
  useEffect(() => {
    if (plugins && PLUGIN_NAV.some((n) => n.id === page) && !pluginNav.some((n) => n.id === page)) setPage('settings')
  }, [plugins]) // eslint-disable-line react-hooks/exhaustive-deps

  const unread = chats.filter((c) => c.unread).length
  const tgCount = chats.filter((c) => c.channel === 'tg').length
  const go = (p, chatId) => { setPage(p); if (chatId !== undefined) setOpenChat(chatId) }
  const n = () => Date.now()
  const searchTo = {
    openChat: (chatId, msgId) => { go('chats', chatId); setChatFocus(msgId ? { chatId, msgId, n: n() } : null) },
    openReceipt: (r, view) => { setReceiptFocus({ id: r.id, chatId: r.chatId, view: !!view, n: n() }); go('cheki') },
    openPage: (p, tab) => { if (p === 'settings') setSettingsTab({ tab, n: n() }); go(p) },
  }

  return (
    <div className="shell">
      {isDemo && <div className="demo-badge">Демо-режим: запущено без Go-бэкенда</div>}
      <aside className="side">
        <div className="brand">
          <div className="brand-mark">S</div>
          <div className="brand-name">SINAPS <span>CRM</span></div>
        </div>
        <button type="button" className="nav-search" title="Поиск по всему (Ctrl+K)" aria-label="Поиск по всему, Ctrl+K" onClick={() => setSearchOpen(true)}>
          <Icon name="search" size={17} />
          <span className="nav-label">Поиск</span>
          <kbd className="nav-label">Ctrl K</kbd>
        </button>
        <nav className="nav" aria-label="Основное">
          {NAV.map((n) => (
            <button key={n.id} type="button" title={n.label} aria-current={page === n.id ? 'page' : undefined} onClick={() => go(n.id)}>
              <Icon name={n.icon} />
              <span className="nav-label">{n.label}</span>
              {n.id === 'chats' && unread > 0 && <span className="count">{unread}</span>}
            </button>
          ))}
          {pluginNav.length > 0 && <div className="nav-group"><span className="nav-label">Плагины</span></div>}
          {pluginNav.map((n) => (
            <button key={n.id} type="button" title={n.label} aria-current={page === n.id ? 'page' : undefined} onClick={() => go(n.id)}>
              <Icon name={n.icon} />
              <span className="nav-label">{n.label}</span>
            </button>
          ))}
        </nav>
        <div className="sources">
          <div className="eyebrow">Источники</div>
          <div className="source">
            <div className="source-ico" style={{ background: 'var(--tg)' }}><TgIcon /></div>
            <div style={{ minWidth: 0 }}>
              <div className="source-name">Telegram</div>
              <div className="source-sub">
                {tg.state === 'ready'
                  ? (settings?.tgFolderName ? `Папка «${settings.tgFolderName}» · ${tgCount}` : 'Папка не выбрана')
                  : 'Не подключён'}
              </div>
            </div>
            <span className="dot" role="img" aria-label={tg.state === 'ready' ? 'Подключён' : 'Не подключён'}
              style={{ background: tg.state === 'ready' ? 'var(--accent)' : 'var(--off)' }} />
          </div>
          <div className="source">
            <div className="source-ico" style={{ background: 'var(--wa)' }}><WaIcon /></div>
            <div style={{ minWidth: 0 }}>
              <div className="source-name">WhatsApp</div>
              <div className="source-sub">
                {wa.state === 'ready' ? `${chats.filter((c) => c.channel === 'wa').length} чатов` : wa.state === 'need_qr' ? 'Ждёт QR' : wa.state === 'connecting' ? 'Подключение…' : 'Не подключён'}
              </div>
            </div>
            <span className="dot" role="img" aria-label={wa.state === 'ready' ? 'Подключён' : 'Не подключён'}
              style={{ background: wa.state === 'ready' ? 'var(--accent)' : 'var(--off)' }} />
          </div>
          <div className="source">
            <div className="source-ico max-icon"><MaxIcon /></div>
            <div>
              <div className="source-name">MAX</div>
              <div className="source-sub">{mx.qr ? 'Ждёт QR' : mx.busy ? 'Загрузка…' : mx.saved ? `Чатов: ${chats.filter(c => c.channel === 'max').length}` : 'Не подключён'}</div>
            </div>
            <span className="dot" style={{ background: mx.saved ? 'var(--accent)' : 'var(--off)' }} />
          </div>
          <div className="source soon">
            <div className="source-ico" style={{ background: 'var(--mail)' }}><MailIcon /></div>
            <div>
              <div className="source-name">Gmail</div>
              <div className="source-sub">Скоро</div>
            </div>
          </div>
        </div>
      </aside>

      <main className="main">
        {page === 'pipeline' && <Pipeline mx={mx} chats={chats} tg={tg} toast={toast} openChat={(id) => go('chats', id)} />}
        {page === 'chats' && <Chats chats={chats} openId={openChat} setOpenId={setOpenChat} toast={toast} tg={tg} wa={wa} plugins={plugins} focus={chatFocus} />}
        {page === 'broadcast' && <Broadcast chats={chats} settings={settings} reloadSettings={reloadSettings} tg={tg} toast={toast} />}
        {page === 'settings' && <Settings settings={settings} reloadSettings={reloadSettings} toast={toast} plugins={plugins} setPlugins={setPlugins} openPage={go} tab={settingsTab} />}
        {page === 'cheki' && pluginOn(plugins, 'cheki') && <Receipts toast={toast} chats={chats} openChat={(id) => go('chats', id)} focus={receiptFocus} />}
        {page === 'notify' && pluginOn(plugins, 'notify') && <Notify toast={toast} plugins={plugins} />}
        {page === 'connect' && <Connect mx={mx} tg={tg} wa={wa} settings={settings} reloadSettings={reloadSettings} toast={toast} done={() => go('pipeline')} />}
      </main>

      {searchOpen && <Search close={() => setSearchOpen(false)} chats={chats} plugins={plugins} toast={toast} {...searchTo} />}

      <div className="toasts" aria-live="polite">
        {toasts.map((t) => <div key={t.id} className={'toast ' + t.kind}>{t.text}</div>)}
      </div>
    </div>
  )
}
