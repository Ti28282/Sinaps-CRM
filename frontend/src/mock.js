// Демо-данные для запуска фронта в браузере без Go (npm run dev).
const listeners = {}
const emit = (ev, data) => (listeners[ev] || []).forEach((cb) => cb(data))
export function mockOn(ev, cb) {
  ;(listeners[ev] ||= []).push(cb)
  return () => (listeners[ev] = listeners[ev].filter((x) => x !== cb))
}

const now = Math.floor(Date.now() / 1000)
const h = 3600
let status = { state: 'no_keys' }
let nextMsg = 1000

const chats = [
  ['Барбершоп «Борода»', 'new', 0, 1, 'Добрый день! А бот для записи сколько стоит и как быстро сделаете?', 0.5],
  ['Стоматология «Улыбка+»', 'new', 0, 1, 'Интересно. Пришлите примеры работ, пожалуйста', 2],
  ['Автосервис «Гараж 24»', 'new', 0, 0, 'Можно созвониться завтра после обеда?', 26],
  ['Школа английского Lingvo', 'sent', 0, 0, 'Здравствуйте! Сделал демо бота записи на пробный урок, показать?', 28, true],
  ['Фитнес-клуб Pulse', 'replied', 60000, 1, 'А интеграция с 1С возможна? Нам важно, чтобы абонементы подтягивались', 4],
  ['Кофейня «Зерно»', 'replied', 35000, 0, 'Давайте обсудим детали в понедельник', 70],
  ['Клиника «Мед-Лайн»', 'deal', 80000, 0, 'Счёт получили, оплатим сегодня до вечера', 6],
  ['Агентство Rent', 'lost', 0, 0, 'Спасибо, пока не актуально', 300],
].map(([title, stage, amount, unread, last, ago, out], i) => ({
  id: i + 1, channel: 'tg', extId: 'u' + i, kind: 'user', title, username: '', phone: '',
  stage, amount, nextStep: '', note: '', tags: '', unread: !!unread, lastMsg: last,
  lastAt: now - Math.round(ago * h), lastOut: !!out, createdAt: now - 10 * 24 * h,
}))

const messages = {}
chats.forEach((c) => {
  messages[c.id] = [
    { id: 1, chatId: c.id, msgId: 1, out: true, date: c.lastAt - 3 * h, text: 'Здравствуйте! Меня зовут Тимур, делаю ботов для записи клиентов. Могу показать демо за 2 минуты.' },
    { id: 2, chatId: c.id, msgId: 2, out: !!c.lastOut, date: c.lastAt, text: c.lastMsg },
  ]
})
const demoPhoto = 'data:image/svg+xml;utf8,' + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="640" height="420"><rect width="640" height="420" fill="#2B2F38"/><circle cx="470" cy="120" r="54" fill="#F5B65C"/><path d="M0 420 L210 190 L360 330 L450 250 L640 420Z" fill="#4A5160"/></svg>')
const fp = chats.find((c) => c.title.startsWith('Фитнес'))
messages[fp.id].splice(1, 0, { id: 500, chatId: fp.id, msgId: 500, out: false, date: fp.lastAt - 600, text: 'Вот так сейчас выглядит наше расписание', mediaKind: 'photo', mediaUrl: demoPhoto })
messages[fp.id][0].deleted = false
messages[fp.id].push({ id: 502, chatId: fp.id, msgId: 502, out: false, date: fp.lastAt + 60, text: '', mediaKind: 'file', fileName: 'Прайс_абонементы_2026.xlsx', fileSize: 48_300 })
messages[fp.id].splice(1, 0, { id: 501, chatId: fp.id, msgId: 501, out: false, date: fp.lastAt - 1200, text: 'Ой, не туда отправил', deleted: true })
const ml = chats.find((c) => c.title.startsWith('Клиника'))
messages[ml.id].push({ id: 600, chatId: ml.id, msgId: 600, out: false, date: ml.lastAt + 120, text: '', mediaKind: 'file', fileName: 'Платёжное поручение №418.pdf', fileSize: 186_000 })
messages[ml.id].unshift(
  { id: 601, chatId: ml.id, msgId: 590, out: false, date: ml.lastAt - 20 * 24 * h, text: 'Можно в бот добавить запись к медсестре на анализы?' },
  { id: 602, chatId: ml.id, msgId: 591, out: true, date: ml.lastAt - 20 * 24 * h + 900, text: 'Да, добавлю отдельной кнопкой «Анализы». Это войдёт в этап 2.' },
  { id: 603, chatId: ml.id, msgId: 592, out: true, date: ml.lastAt - 26 * h, text: 'Отправил счёт на этап 2 — 25 000 ₽' },
)
const events = {}
events[ml.id] = [{ kind: 'note', text: 'Заметка: главврач отвечает утром, писать до 11:00', at: ml.lastAt - 5 * 24 * h }, { kind: 'stage', text: 'Этап → Сделка', at: ml.lastAt - 2 * 24 * h }]
// демо-поиск: те же правила, что в Go (начало слова, ё = е, сумма по цифрам)
const norm = (s) => String(s || '').toLowerCase().replace(/ё/g, 'е')
const words = (q) => norm(q).split(/[^\p{L}\p{N}]+/u).filter(Boolean)
const matchWords = (text, ws) => { const tw = words(text); return ws.length > 0 && ws.every((w) => tw.some((t) => t.startsWith(w))) }
function demoAmount(q) {
  const m = String(q).toLowerCase().match(/^\s*(\d[\d\s]*(?:[.,]\d+)?)\s*(к|k|тыс\.?)?\s*(₽|руб\.?|р\.?|сом|₸|\$)?\s*$/)
  if (!m) return 0
  let f = parseFloat(m[1].replace(/\s/g, '').replace(',', '.')); if (m[2]) f *= 1000
  return f < 100 ? 0 : Math.round(f)
}
function demoSearch(q) {
  const ws = words(q)
  const out = { q, clients: [], messages: [], receipts: [], files: [], events: [], counts: {}, amount: demoAmount(q) }
  if (!ws.length) return out
  const nq = ws.join(' '), dq = String(q).replace(/\D/g, '')
  const push = (k, list, x) => { out.counts[k] = (out.counts[k] || 0) + 1; if (list.length < 50) list.push(x) }
  chats.forEach((c) => { if (norm(c.title).includes(nq) || matchWords(c.title + ' ' + c.username + ' ' + c.note + ' ' + c.nextStep + ' ' + c.tags, ws) || (dq.length >= 4 && c.phone.replace(/\D/g, '').includes(dq)) || (out.amount && c.amount === out.amount)) push('client', out.clients, c) })
  const all = Object.values(messages).flat().sort((a, b) => b.date - a.date)
  all.forEach((m) => {
    const c = find(m.chatId); if (!c) return
    if (m.text && (matchWords(m.text, ws) || (out.amount && m.text.replace(/\s/g, '').includes(String(out.amount))))) push('msg', out.messages, { ...m, chatTitle: c.title, channel: c.channel, snippet: m.text })
    if (m.mediaKind === 'file' && (norm(m.fileName).includes(nq) || matchWords(m.fileName, ws))) push('file', out.files, { ...m, chatTitle: c.title, channel: c.channel })
  })
  Object.entries(events).forEach(([id, list]) => list.forEach((e) => { const c = find(Number(id)); if (c && matchWords(e.text, ws)) push('event', out.events, { chatId: c.id, chatTitle: c.title, channel: c.channel, kind: e.kind, text: e.text, at: e.at }) }))
  if (pluginsView().items.some((p) => p.id === 'cheki' && p.status === 'on')) {
    receipts.slice().sort((a, b) => b.paidAt - a.paidAt).forEach((r) => {
      const text = r.chatTitle + ' ' + r.what + ' ' + r.fileName + ' ' + r.parts.map((p) => (allTypes().find((t) => t.id === p.kind)?.label || '') + ' ' + p.what).join(' ')
      const ok = out.amount ? r.amount === out.amount || r.parts.some((p) => p.amount === out.amount) : matchWords(text, ws) || norm(r.chatTitle).includes(nq)
      if (ok) push('receipt', out.receipts, r)
    })
  }
  return out
}
let savedTheme = 'dark'
try { savedTheme = localStorage.getItem('sinaps-theme') || 'dark' } catch {}
const hiddenExt = new Set()
let mx = {}
let demoLogin
const maxDemo = [{ key: '17:18', name: 'Студия Линия' }, { key: '17:19', name: 'Елена' }]
let waStatus = { state: 'off' }
const setWa = (s) => { waStatus = s; emit('wa:status', s) }
const waKnown = [
  { jid: '79161234567@s.whatsapp.net', name: 'Салон Lumière', lastAt: now - 2 * h, lastMsg: 'Здравствуйте! Сколько стоит бот для записи?' },
  { jid: '79035550011@s.whatsapp.net', name: 'Мама', lastAt: now - 5 * h, lastMsg: 'Позвони вечером' },
  { jid: '77017778899@s.whatsapp.net', name: 'Автосервис «Мотор»', lastAt: now - 30 * h, lastMsg: 'Пришлите, пожалуйста, КП' },
  { jid: '996700123456@s.whatsapp.net', name: 'Азамат', lastAt: now - 60 * h, lastMsg: 'Ок, спасибо' },
]
const appConfig = { theme: savedTheme, plugins: {} }

const find = (id) => chats.find((c) => c.id === id)

// ---- плагины (демо) ----
const chekiFields = [
  { key: 'currency', label: 'Валюта по умолчанию', type: 'select', options: ['₽ рубль', 'сом', '₸ тенге', '$ доллар'], default: '₽ рубль' },
  { key: 'sumToDeal', label: 'Сумма чеков → «Сумма сделки» клиента', type: 'bool', default: true },
  { key: 'firstToDeal', label: 'Первый чек переводит клиента в «Сделка»', type: 'bool', default: true },
]
const notifyFields = [
  { key: 'evMsg', label: 'Клиент написал', type: 'bool', default: true },
  { key: 'evFresh', label: 'Новый клиент', type: 'bool', default: true },
  { key: 'evReply', label: 'Ответил на рассылку', type: 'bool', default: true },
  { key: 'evSilent', label: 'Клиент молчит 3 дня', type: 'bool', default: false },
  { key: 'evWait', label: 'Чек ждёт оплаты больше 5 дней', type: 'bool', default: false },
  { key: 'evAlarm', label: 'CRM потеряла связь', type: 'bool', default: true },
  { key: 'show', label: 'Что видно в уведомлении', type: 'select', options: ['Имя и текст сообщения', 'Только имя клиента', 'Только «новое сообщение»'], default: 'Имя и текст сообщения' },
  { key: 'skipActive', label: 'Не присылать, пока я сам в CRM', type: 'bool', default: true },
  { key: 'quiet', label: 'Тихие часы 23:00–08:00', type: 'bool', default: true },
  { key: 'group', label: 'Несколько сообщений подряд — одним уведомлением', type: 'bool', default: true },
]
const notifyDemo = { devices: [{ id: 'd1', name: 'Samsung Galaxy A54', pairedAt: now - 86400, lastSeen: now - 60, online: true }], pairing: null }
const notifyView = () => ({ running: true, port: 47815, addrs: ['192.168.1.42'], devices: [...notifyDemo.devices], pairing: notifyDemo.pairing,
  pairUrl: notifyDemo.pairing ? 'sinaps://pair?h=192.168.1.42&p=47815&c=' + notifyDemo.pairing.code : '', apkUrl: '' })
const chekiDefaults = Object.fromEntries(chekiFields.map((f) => [f.key, f.default]))
const pluginSettings = {}
const demoPlugins = [
  { file: 'cheki.sinaps', id: 'cheki', name: 'Чеки', version: '0.2', description: 'Чеки по клиентам из воронки: сумма, за что, статистика и история', icon: 'receipt', requires: [], fields: chekiFields, enabled: true, base: 'ok' },
  { file: 'notify.sinaps', id: 'notify', name: 'Уведомления на телефон', version: '0.1', description: 'Своё приложение на Android: принимает сообщения клиентов в фоне и показывает их', icon: 'bell', requires: [], fields: notifyFields, enabled: true, base: 'ok' },
  { file: 'moy-nalog.sinaps', id: 'moy-nalog', name: '«Мой налог»', version: '0.1', description: 'Чек самозанятого по отмеченному чеку', icon: 'puzzle', requires: ['cheki'], fields: [], enabled: false, base: 'error', error: 'Эта версия CRM не умеет запускать плагин «moy-nalog»' },
  { file: 'old-reports.sinaps', id: 'reports', name: 'Отчёты', version: '0.3', description: '', icon: 'puzzle', requires: [], fields: [], enabled: false, base: 'error', error: 'Нужна CRM v1.4 или новее' },
  { file: 'photos.sinaps', id: '', name: '', version: '', description: '', icon: '', requires: [], fields: [], enabled: false, base: 'invalid', error: 'В архиве нет manifest.json' },
]
function pluginsView() {
  const on = new Set(demoPlugins.filter((p) => p.base === 'ok' && p.enabled).map((p) => p.id))
  const items = demoPlugins.map((p) => {
    const names = p.requires.map((r) => demoPlugins.find((x) => x.id === r)?.name || r)
    let status = p.base === 'ok' ? (p.enabled ? 'on' : 'off') : p.base
    let error = p.error || ''
    if (status === 'on' && p.requires.some((r) => !on.has(r))) { status = 'wait'; error = 'Включите «' + names.join('», «') + '», чтобы плагин заработал' }
    return { ...p, status, error, requiresNames: names }
  })
  return { dir: '~/.config/SINAPS-CRM/plugins', found: items.length, items }
}

// ---- чеки (демо) ----
const day = 86400
const ago = (d) => now - d * day
const TYPES = [
  { id: 'project', label: 'В счёт проекта', short: 'Проект', color: '#C8F25A', inProject: true },
  { id: 'edits', label: 'Правки', short: 'Правки', color: '#F5B65C', inProject: false },
  { id: 'site', label: 'Доп. работы по сайту', short: 'Сайт', color: '#8CCDF5', inProject: false },
  { id: 'support', label: 'Поддержка', short: 'Поддержка', color: '#B39DFF', inProject: false },
]
const customTypes = []
const allTypes = () => [...TYPES, ...customTypes.map((t, i) => ({ id: 'c:' + t, label: t, short: t, color: ['#F59BB0', '#7FE0AE', '#E8A0F0'][i % 3], inProject: false }))]
const projects = { [fp.id]: { name: 'Бот записи + 1С', price: 67000 }, [ml.id]: { name: 'Бот записи', price: 80000 }, 4: { name: 'Бот пробного урока', price: 45000 } }
const DEMO_FILES = [['Платёжное поручение №418.png', 186000, 'tg'], ['чек_sber_2110.png', 142000, 'pc'], null, null, ['pp_312.png', 98000, 'tg'], null, ['чек.png', 120000, 'pc']]
let receipts = [
  [ml.id, 'Клиника «Мед-Лайн»', 'paid', 3, [['project', 'Этап 2', 25000]]],
  [fp.id, 'Фитнес-клуб Pulse', 'paid', 11, [['project', 'Предоплата 50%', 33500], ['edits', 'Правки расписания', 2500]]],
  [3, 'Автосервис «Гараж 24»', 'wait', 30, [['project', 'Предоплата', 17500]]],
  [4, 'Школа английского Lingvo', 'paid', 44, [['project', 'Весь проект', 45000]]],
  [ml.id, 'Клиника «Мед-Лайн»', 'paid', 50, [['project', 'Этап 1', 40000], ['edits', '3 правки', 9000]]],
  [fp.id, 'Фитнес-клуб Pulse', 'paid', 72, [['site', 'Страница с ценами', 7000]]],
  [6, 'Кофейня «Зерно»', 'paid', 140, [['site', 'Лендинг', 32000]]],
  [ml.id, 'Клиника «Мед-Лайн»', 'paid', 200, [['support', 'Поддержка', 12000]]],
].map(([chatId, chatTitle, status, d, parts], i) => {
  const ps = parts.map(([kind, what, amount]) => ({ kind, what, amount }))
  const f = DEMO_FILES[i]
  return { id: i + 1, chatId, msgId: 0, chatTitle, channel: 'tg', what: ps.map((p) => p.what).join('; '), status, amount: ps.reduce((a, p) => a + p.amount, 0), currency: '₽', paidAt: ago(d), createdAt: ago(d), parts: ps,
    fileName: f ? f[0] : '', fileSize: f ? f[1] : 0, fileSrc: f ? f[2] : '', hasFile: !!f }
})
// демо: картинка «чека из банка» для окна просмотра
function receiptPicture(r) {
  const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]))
  const date = new Date(r.paidAt * 1000).toLocaleDateString('ru-RU')
  const sum = (r.amount || 0).toLocaleString('ru-RU') + ' ' + r.currency
  const row = (y, k, v) => `<text x="40" y="${y}" fill="#6B7079" font-size="22">${k}</text><text x="560" y="${y}" fill="#1A1B1E" font-size="22" text-anchor="end">${esc(v)}</text>`
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="600" height="820" font-family="Arial, sans-serif"><rect width="600" height="820" fill="#FAFAF7"/>
<rect x="40" y="40" width="64" height="64" rx="16" fill="#21A038"/><text x="124" y="84" font-size="30" font-weight="700" fill="#1A1B1E">Банк</text>
<text x="40" y="170" font-size="26" fill="#6B7079">Чек по операции</text><text x="40" y="236" font-size="52" font-weight="700" fill="#1A1B1E">${esc(sum)}</text>
<line x1="40" y1="280" x2="560" y2="280" stroke="#E2E2DC" stroke-width="2"/>
${row(330, 'Дата', date + ' 14:02')}${row(380, 'Операция', 'Перевод')}${row(430, 'Отправитель', r.chatTitle)}${row(480, 'Получатель', 'Тимур С.')}${row(530, 'Комиссия', '0 ' + r.currency)}
<rect x="40" y="600" width="250" height="56" rx="28" fill="#E6F6E9"/><text x="165" y="636" font-size="22" fill="#21A038" text-anchor="middle">✓ Исполнено</text></svg>`
  return 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg)
}
const cleanParts = (parts) => (parts || []).map((p) => ({ kind: p.kind || 'project', what: (p.what || '').trim(), amount: p.amount || 0 })).filter((p) => p.amount || p.what)
const MONTHS = ['янв', 'фев', 'мар', 'апр', 'май', 'июн', 'июл', 'авг', 'сен', 'окт', 'ноя', 'дек']
function afterReceipts(chatId, paid) {
  const c = find(chatId)
  if (c) {
    c.amount = receipts.filter((x) => x.chatId === chatId && x.status === 'paid').reduce((a, x) => a + x.amount, 0)
    if (paid) c.stage = 'deal'
  }
  emit('receipts:changed', chatId); emit('chats:changed')
}
function demoReport(chatId, period, kind) {
  const d = new Date()
  const from = period === 'all' ? 0 : period === 'quarter' ? new Date(d.getFullYear(), d.getMonth() - 2, 1).getTime() / 1000 : new Date(d.getFullYear(), 0, 1).getTime() / 1000
  const months = Array.from({ length: 12 }, (_, i) => { const m = new Date(d.getFullYear(), d.getMonth() - 11 + i, 1); return { label: MONTHS[m.getMonth()], sum: 0, key: m.getFullYear() * 12 + m.getMonth() } })
  const sumOf = (r) => (kind ? r.parts.filter((p) => p.kind === kind).reduce((a, p) => a + p.amount, 0) : r.amount)
  const has = (r) => !kind || r.parts.some((p) => p.kind === kind)
  const sorted = [...receipts].sort((a, b) => b.paidAt - a.paidAt)
  const mine = sorted.filter((r) => !chatId || r.chatId === chatId)
  const rows = mine.filter((r) => r.paidAt >= from && has(r))
  mine.filter((r) => r.status === 'paid' && has(r)).forEach((r) => { const t = new Date(r.paidAt * 1000); const m = months.find((x) => x.key === t.getFullYear() * 12 + t.getMonth()); if (m) m.sum += sumOf(r) })
  const paid = rows.filter((r) => r.status === 'paid')
  const total = paid.reduce((a, r) => a + sumOf(r), 0)
  const by = {}; sorted.filter((r) => r.paidAt >= from && r.status === 'paid' && has(r)).forEach((r) => { (by[r.chatId] ||= { chatId: r.chatId, title: r.chatTitle, channel: r.channel, sum: 0 }).sum += sumOf(r) })
  const cl = {}; sorted.forEach((r) => { cl[r.chatId] ||= { chatId: r.chatId, title: r.chatTitle, channel: r.channel, sum: 0 } })
  const types = allTypes().map((t) => ({ ...t, sum: 0, count: 0 }))
  mine.filter((r) => r.paidAt >= from && r.status === 'paid').forEach((r) => r.parts.forEach((p) => { const t = types.find((x) => x.id === p.kind); if (t) { t.sum += p.amount; t.count++ } }))
  return { rows, total, wait: rows.filter((r) => r.status === 'wait').reduce((a, r) => a + sumOf(r), 0), avg: paid.length ? Math.round(total / paid.length) : 0, count: rows.length, months, top: Object.values(by).sort((a, b) => b.sum - a.sum).slice(0, 5), clients: Object.values(cl).sort((a, b) => a.title.localeCompare(b.title)), types: types.filter((t) => t.sum > 0 || !t.id.startsWith('c:')), allTypes: allTypes(), currency: '₽', year: d.getFullYear() }
}

const wait = (ms = 250) => new Promise((r) => setTimeout(r, ms))
let bc = { running: false, total: 0, done: 0, failed: 0, current: '', nextAt: 0, lastError: '' }
let sentToday = 3
let settings = { background: false, tgApiId: 0, hasApiHash: false, tgFolderId: 0, tgFolderName: '', historyLimit: 200, autoSync: true, dailyLimit: 20, template: '{name}, здравствуйте! Это Тимур, SINAPS. Делаю ботов и ИИ-автоматизацию для бизнеса: запись клиентов, ответы 24/7, заявки сразу в таблицу. Если есть что автоматизировать — подскажу бесплатно. Актуально?' }
const setStatus = (s) => { status = s; emit('tg:status', s) }


export const mock = {
  receiptFileUrl: (r) => receiptPicture(r),
  Search: async (q) => { await wait(60); return demoSearch(q) },
  SearchContext: async (chatId, msgId) => { const l = messages[chatId] || []; const i = l.findIndex((m) => m.msgId === msgId); return i < 0 ? [] : l.slice(Math.max(0, i - 2), i + 3) },
  ChatAround: async (chatId) => [...(messages[chatId] || [])],
  PickReceiptFile: async () => ({ path: '/home/timur/Загрузки/Чек_Сбер_' + new Date().toLocaleDateString('ru-RU') + '.png', name: 'Чек_Сбер_' + new Date().toLocaleDateString('ru-RU') + '.png', size: 182000, isImage: true }),
  ReceiptChatFiles: async (chatId) => { await wait(250); return chatId % 2 ? [
    { msgId: 901, name: 'Фото ' + new Date((now - 3600) * 1000).toLocaleDateString('ru-RU') + '.jpg', size: 0, date: now - 3600, kind: 'photo', out: false },
    { msgId: 870, name: 'Платёжка_ноябрь.pdf', size: 214000, date: now - 2 * day, kind: 'file', out: false },
    { msgId: 640, name: 'КП_бот_записи.pdf', size: 980000, date: now - 20 * day, kind: 'file', out: true },
  ] : [] },
  AttachReceiptFile: async (id, src) => {
    await wait(300)
    const r = receipts.find((x) => x.id === id); if (!r) throw new Error('чек не найден')
    r.fileName = src.path ? src.path.split(/[\\/]/).pop() : 'Платёжка_ноябрь.png'
    r.fileSize = 182000; r.fileSrc = src.path ? 'pc' : r.channel; r.hasFile = true
    emit('receipts:changed', r.chatId); return { ...r }
  },
  RemoveReceiptFile: async (id) => { const r = receipts.find((x) => x.id === id); if (r) { r.fileName = ''; r.fileSize = 0; r.fileSrc = ''; r.hasFile = false; emit('receipts:changed', r.chatId) } return { ...r } },
  OpenReceiptFile: async () => {},
  RevealReceiptFile: async () => {},
  GetInfo: async () => ({ version: '0.4.0-demo', dataDir: '~/.config/SINAPS-CRM' }),
  OpenDataDir: async () => {},
  GetSettings: async () => ({ ...settings }),
  SaveSettings: async (p) => { Object.assign(settings, Object.fromEntries(Object.entries(p).filter(([, v]) => v != null))) },

  GetConfig: async () => ({ ...appConfig }),
  SetTheme: async (theme) => { appConfig.theme = theme === 'light' ? 'light' : 'dark'; try { localStorage.setItem('sinaps-theme', appConfig.theme) } catch {} ; return { ...appConfig } },
  Plugins: async () => pluginsView(),
  SetPluginEnabled: async (id, on) => { const p = demoPlugins.find((x) => x.id === id); if (p) p.enabled = on; const v = pluginsView(); emit('plugins:changed', v); emit('chats:changed'); return v },
  PluginSettings: async (id) => ({ ...Object.fromEntries((demoPlugins.find((p) => p.id === id)?.fields || []).map((f) => [f.key, f.default])), ...(pluginSettings[id] || {}) }),
  NotifyState: async () => notifyView(),
  NotifyStartPairing: async () => { notifyDemo.pairing = { code: '48213975', expiresAt: Math.floor(Date.now() / 1000) + 300 }; return notifyView() },
  NotifyCancelPairing: async () => { notifyDemo.pairing = null; return notifyView() },
  NotifyUnpair: async (id) => { notifyDemo.devices = notifyDemo.devices.filter((d) => d.id !== id); return notifyView() },
  NotifyTest: async () => { await wait(300) },
  OpenApkPage: async () => {},
  SetWindowActive: async () => {},
  QuitApp: async () => {},
  SavePluginSettings: async (id, st) => { pluginSettings[id] = st },
  OpenPluginsDir: async () => {},
  ChoosePluginsDir: async () => pluginsView(),
  InstallPlugin: async (path) => { const file = path.split('/').pop(); if (!demoPlugins.some((p) => p.file === file)) demoPlugins.push({ file, id: file.replace(/\.sinaps$/, ''), name: file.replace(/\.sinaps$/, ''), version: '0.1', description: '', icon: 'puzzle', requires: [], fields: [], enabled: false, base: 'error', error: 'Эта версия CRM не умеет запускать этот плагин' }); const v = pluginsView(); emit('plugins:changed', v); return v },
  RevealPlugin: async () => {},
  CreateReceipt: async (r) => {
    await wait(200)
    const c = find(r.chatId); if (!c) throw new Error('выберите клиента')
    const parts = cleanParts(r.parts); const amount = parts.reduce((a, p) => a + p.amount, 0)
    if (!parts.length) throw new Error('добавьте хотя бы одну часть чека')
    if (!(amount > 0) && r.status !== 'wait') throw new Error('укажите сумму хотя бы в одной части чека')
    const paidAt = r.date ? Math.floor(new Date(r.date + 'T12:00:00').getTime() / 1000) : now
    const rec = { id: Math.max(0, ...receipts.map((x) => x.id)) + 1, chatId: r.chatId, msgId: 0, chatTitle: c.title, channel: c.channel, fileName: '', amount, currency: '₽', status: r.status || 'paid', what: parts.map((p) => p.what).filter(Boolean).join('; '), paidAt, createdAt: now, parts }
    receipts.push(rec); afterReceipts(r.chatId, rec.status === 'paid'); return rec
  },
  UpdateReceipt: async (id, r) => {
    const rec = receipts.find((x) => x.id === id); if (!rec) throw new Error('чек не найден')
    const parts = cleanParts(r.parts); if (!parts.length) throw new Error('добавьте хотя бы одну часть чека')
    Object.assign(rec, { parts, amount: parts.reduce((a, p) => a + p.amount, 0), status: r.status, what: parts.map((p) => p.what).filter(Boolean).join('; '), paidAt: r.date ? Math.floor(new Date(r.date + 'T12:00:00').getTime() / 1000) : rec.paidAt })
    afterReceipts(rec.chatId, rec.status === 'paid'); return rec
  },
  DeleteReceipt: async (id) => { const rec = receipts.find((x) => x.id === id); receipts = receipts.filter((x) => x.id !== id); if (rec) afterReceipts(rec.chatId, false) },
  ReceiptTypes: async () => allTypes(),
  AddReceiptType: async (label) => { label = (label || '').trim(); if (!label) throw new Error('введите название типа'); if (!allTypes().some((t) => t.label.toLowerCase() === label.toLowerCase())) customTypes.push(label); return allTypes() },
  ChekiProject: async (chatId) => {
    const p = projects[chatId] || { name: '', price: 0 }
    let paid = 0, extra = 0
    receipts.filter((r) => r.chatId === chatId && r.status === 'paid').forEach((r) => r.parts.forEach((x) => { if (x.kind === 'project') paid += x.amount; else extra += x.amount }))
    return { chatId, name: p.name, price: p.price, paid, extra, left: Math.max(0, p.price - paid) }
  },
  SetChekiProject: async (chatId, name, price) => { projects[chatId] = { name: name.trim(), price }; emit('receipts:changed', chatId); return mock.ChekiProject(chatId) },
  Receipts: async ({ chatId, period, kind }) => demoReport(chatId, period, kind),
  ChekiSummary: async () => ({ count: receipts.length, sumYear: receipts.filter((r) => r.status === 'paid').reduce((a, r) => a + r.amount, 0), clients: new Set(receipts.map((r) => r.chatId)).size, year: new Date().getFullYear(), currency: '₽' }),
  ExportReceipts: async () => { await wait(400); return { path: '/home/timur/sinaps-cheki.xlsx', count: receipts.length } },
  RemoveMessage: async (chatId, msgId) => {
    messages[chatId] = messages[chatId].filter((m) => m.msgId !== msgId)
    emit('message:deleted', { chatId, removed: [msgId], marked: [] }); emit('chats:changed')
  },
  MaxStatus: async () => mx,
  MaxLoginPhone: async () => new Promise((resolve, reject) => {
    demoLogin = { resolve, reject }
    mx = { busy: true, codeLength: 6 }
    emit('max:status', mx)
  }),
  MaxCode: async () => {
    demoLogin?.resolve(await mock.MaxDialogs())
    demoLogin = null
  },
  MaxDialogs: async () => {
    mx = { saved: true, name: 'Демо MAX' }
    emit('max:status', mx)
    return maxDemo.map(r => ({ ...r, inCrm: chats.some(c => c.channel === 'max' && c.extId === r.key) }))
  },
  MaxForget: async () => { mx = {}; emit('max:status', mx) },
  MaxCancel: async () => {
    demoLogin?.reject(new Error('context canceled'))
    demoLogin = null
    mx = {}
    emit('max:status', mx)
  },
  MaxSync: async () => ({ chats: chats.filter(c => c.channel === 'max').length, newMessages: 0 }),
  MaxImport: async keys => {
    let added = 0
    for (const row of maxDemo) {
      if (!keys.includes(row.key) || chats.some(c => c.extId === row.key)) continue
      const id = Math.max(0, ...chats.map(c => c.id)) + 1
      const lastMsg = 'Когда можно посмотреть демонстрацию?'
      chats.push({ id, channel: 'max', extId: row.key, kind: 'user', title: row.name, username: '', phone: '', stage: 'new', amount: 0, nextStep: '', note: '', tags: '', unread: false, lastMsg, lastAt: now, lastOut: false, createdAt: now })
      messages[id] = [{ id: ++nextMsg, chatId: id, msgId: nextMsg, out: false, text: lastMsg, date: now }]
      added++
    }
    emit('chats:changed')
    return { chats: keys.length, newMessages: added }
  },
  WaStatus: async () => waStatus,
  WaConnect: async () => {
    setWa({ state: 'connecting' }); await wait(600)
    setWa({ state: 'need_qr', qr: '2@demo,' + Date.now() })
    setTimeout(() => { if (waStatus.state === 'need_qr') { setWa({ state: 'ready', name: 'Тимур', phone: '+996555000111', known: 0, syncing: true }); setTimeout(() => { setWa({ ...waStatus, syncing: false, known: waKnown.length }); emit('wa:known') }, 1500) } }, 6000)
  },
  WaLogout: async () => setWa({ state: 'off' }),
  WaKnownChats: async () => waKnown.map((k) => ({ ...k, inCrm: chats.some((c) => c.channel === 'wa' && c.extId === k.jid), hidden: false })),
  WaAddChats: async (jids) => {
    let n = 0
    jids.forEach((jid) => {
      const k = waKnown.find((x) => x.jid === jid); if (!k || chats.some((c) => c.extId === jid)) return
      const id = Math.max(...chats.map((c) => c.id)) + 1
      chats.push({ id, channel: 'wa', extId: jid, kind: 'user', title: k.name, username: '', phone: jid.split('@')[0], stage: 'new', amount: 0, nextStep: '', note: '', tags: '', unread: false, lastMsg: k.lastMsg, lastAt: k.lastAt, lastOut: false, createdAt: k.lastAt })
      messages[id] = [{ id: ++nextMsg, chatId: id, msgId: nextMsg, out: false, text: k.lastMsg, date: k.lastAt }]
      n++
    })
    emit('chats:changed'); return { added: n, messages: n }
  },
  WaHideChats: async (m) => { Object.keys(m).forEach((e) => { const i = chats.findIndex((c) => c.extId === e); if (i >= 0) chats.splice(i, 1) }); emit('chats:changed'); return Object.keys(m).length },
  TgStatus: async () => status,
  TgSaveKeys: async (id) => { settings.tgApiId = id; settings.hasApiHash = true; setStatus({ state: 'connecting' }); await wait(600); setStatus({ state: 'need_phone' }) },
  TgSendCode: async (phone) => { await wait(); setStatus({ state: 'need_code', phone, codeVia: 'app', nextVia: 'sms', timeout: 30 }) },
  TgResendCode: async () => { await wait(); setStatus({ ...status, codeVia: 'sms', nextVia: 'call', timeout: 60 }) },
  TgStartQR: async () => {
    setStatus({ state: 'need_qr', qrUrl: 'tg://login?token=demo' + Date.now(), qrExpire: Math.floor(Date.now() / 1000) + 30 })
    setTimeout(() => status.state === 'need_qr' && setStatus({ state: 'ready', name: 'Тимур', username: 'TimurDevel' }), 8000)
  },
  TgCancelQR: async () => setStatus({ state: 'need_phone' }),
  TgSignIn: async () => { await wait(); setStatus({ state: 'ready', name: 'Тимур', username: 'TimurDevel', phone: '+996…' }) },
  TgPassword: async () => { await wait(); setStatus({ state: 'ready', name: 'Тимур', username: 'TimurDevel' }) },
  TgLogout: async () => setStatus({ state: 'no_keys' }),
  TgFolders: async () => [
    { id: 2, title: 'clients', count: chats.length, hasRules: false },
    { id: 3, title: 'Работа', count: 23, hasRules: false },
    { id: 4, title: 'Личное', count: 17, hasRules: true },
  ],
  SyncFolder: async (id, name) => {
    settings.tgFolderId = id; settings.tgFolderName = name
    for (let i = 0; i <= chats.length; i++) { emit('sync:progress', { done: i, total: chats.length }); await wait(120) }
    emit('chats:changed')
    return { chats: chats.length, newChats: 0, newMessages: 0, skipped: 0 }
  },
  FolderChats: async (id) => {
    await wait(300)
    if (id === 2) return [...chats.map((c) => ({ extId: c.extId, title: c.title, byRule: false, inCrm: true, hidden: false })),
      ...[...hiddenExt].map((e) => ({ extId: e, title: 'Скрытый чат ' + e, byRule: false, inCrm: false, hidden: true }))]
    return Array.from({ length: id === 4 ? 17 : 23 }, (_, i) => ({ extId: 'x' + id + '_' + i, title: (id === 4 ? 'Контакт ' : 'Чат ') + (i + 1), byRule: id === 4 }))
  },
  HideChats: async (m) => {
    await wait(300); let n = 0
    Object.keys(m).forEach((e) => { hiddenExt.add(e); const i = chats.findIndex((c) => c.extId === e); if (i >= 0) { chats.splice(i, 1); n++ } })
    emit('chats:changed'); return n
  },
  UnhideChats: async (ids) => { ids.forEach((e) => hiddenExt.delete(e)) },
  Resync: async () => mock.SyncFolder(settings.tgFolderId || 2, settings.tgFolderName || 'clients'),

  ListChats: async (channel, search) => {
    const q = (search || '').toLowerCase()
    return chats
      .filter((c) => channel === 'all' || !channel || c.channel === channel)
      .filter((c) => !q || (c.title + c.lastMsg + c.note).toLowerCase().includes(q))
      .sort((a, b) => b.lastAt - a.lastAt)
      .map((c) => ({ ...c }))
  },
  GetChat: async (id) => ({ chat: { ...find(id) }, messages: [...(messages[id] || [])], events: [...(events[id] || []), { kind: 'import', text: 'Импорт из Telegram', at: find(id).createdAt }], receipts: pluginsView().items.some((p) => p.id === 'cheki' && p.status === 'on') ? receipts.filter((r) => r.chatId === id).sort((a, b) => b.paidAt - a.paidAt) : null }),
  UpdateChat: async (id, p) => {
    const c = find(id)
    if (p.stage && p.stage !== c.stage) (events[id] ||= []).unshift({ kind: 'stage', text: 'Этап изменён', at: Math.floor(Date.now() / 1000) })
    Object.entries(p).forEach(([k, v]) => v != null && (c[k] = v))
    emit('chats:changed')
  },
  MarkRead: async (id) => { find(id).unread = false; emit('chats:changed') },
  DeleteChat: async (id) => { chats.splice(chats.indexOf(find(id)), 1); emit('chats:changed') },
  SendMessage: async (id, text) => {
    await wait(200)
    const c = find(id)
    const m = { id: ++nextMsg, chatId: id, msgId: nextMsg, out: true, text, date: Math.floor(Date.now() / 1000) }
    messages[id].push(m)
    Object.assign(c, { lastMsg: text, lastAt: m.date, lastOut: true, unread: false })
    if (c.stage === 'new') c.stage = 'sent'
    emit('message:new', m); emit('chats:changed')
  },
  DeleteMessage: async (chatId, msgId) => {
    messages[chatId] = messages[chatId].filter((m) => m.msgId !== msgId)
    emit('message:deleted', { chatId, removed: [msgId], marked: [] }); emit('chats:changed')
  },
  ExportData: async (fmt) => { await wait(500); return { path: '/home/timur/sinaps-crm-2026-11-01.' + (fmt === 'sqlite' ? 'db' : fmt), count: chats.length } },
  PickImportFile: async () => '/home/timur/Загрузки/лиды-2гис.xlsx',
  PreviewImport: async (path) => { await wait(400); return { kind: 'table', file: path.split('/').pop(), rows: 42, create: 39, update: 3, skip: 0, problems: ['строка 17: неизвестный этап «думает» — этап не изменится'], sample: [['Стоматология «Дента»', 'Новые', '', 'новый'], ['Фитнес-клуб Pulse', 'Сделка', '60000', 'обновить'], ['Барбершоп Top Gun', 'Новые', '', 'новый']] } },
  ImportTable: async () => { await wait(700); return { created: 39, updated: 3, skipped: 0, problems: [] } },
  RestoreDatabase: async () => {},
  ShowInFolder: async () => {},
  PickFile: async () => (Math.random() > 0.5 ? '/home/timur/Документы/КП SINAPS.pdf' : '/home/timur/Изображения/скрин.png'),
  FileInfo: async (path) => { const name = path.split('/').pop(); return { path, name, size: name.endsWith('.pdf') ? 2_450_000 : 830_000, isImage: /\.(png|jpe?g|webp)$/i.test(name), tooBig: false } },
  SendFile: async (chatId, path, caption, asPhoto) => {
    const total = 2_000_000
    for (let d = 0; d <= total; d += 400_000) { emit('upload:progress', { chatId, done: d, total }); await wait(200) }
    const name = path.split('/').pop()
    const m = asPhoto
      ? { id: ++nextMsg, chatId, msgId: nextMsg, out: true, text: caption, date: Math.floor(Date.now() / 1000), mediaKind: 'photo', mediaUrl: demoPhoto }
      : { id: ++nextMsg, chatId, msgId: nextMsg, out: true, text: caption, date: Math.floor(Date.now() / 1000), mediaKind: 'file', fileName: name, fileSize: 2_450_000 }
    messages[chatId].push(m); emit('message:new', m); emit('chats:changed')
  },
  OpenAttachment: async () => { await wait(600) },
  Stats: async () => {
    const s = { total: chats.length, unread: 0, pipeline: 0, won: 0, byStage: {}, byChannel: { tg: chats.length } }
    chats.forEach((c) => { s.byStage[c.stage] = (s.byStage[c.stage] || 0) + 1; if (c.unread) s.unread++; if (c.stage === 'deal') s.won++; if (!['deal', 'lost'].includes(c.stage)) s.pipeline += c.amount })
    return s
  },

  BroadcastStatus: async () => ({ ...bc, sentToday, dailyLimit: settings.dailyLimit }),
  PreviewTemplate: async (tpl, id) => {
    const c = find(id) || { title: '' }
    return tpl.replaceAll('{name}', c.title.split(' ')[0] || 'Здравствуйте').replaceAll('{title}', c.title)
  },
  StartBroadcast: async (req) => {
    const { chatIds } = req
    settings.template = req.template || settings.template
    bc = { running: true, total: chatIds.length, done: 0, failed: 0, current: '', nextAt: 0, lastError: '' }
    const push = () => emit('broadcast:status', { ...bc, sentToday, dailyLimit: settings.dailyLimit })
    push()
    ;(async () => {
      for (const id of chatIds) {
        if (!bc.running) break
        bc.current = find(id)?.title || ''; push(); await wait(900)
        bc.done++; sentToday++; const c = find(id); if (c && c.stage === 'new') c.stage = 'sent'
        emit('chats:changed')
        bc.current = ''; bc.nextAt = Math.floor(Date.now() / 1000) + 3; push(); await wait(1500)
      }
      bc.running = false; bc.nextAt = 0; push()
    })()
  },
  StopBroadcast: async () => { bc.running = false },
}

// в демо иногда «пишет» клиент — чтобы было видно живые обновления
setInterval(() => {
  if (status.state !== 'ready') return
  const c = chats[Math.floor(Math.random() * chats.length)]
  const m = { id: ++nextMsg, chatId: c.id, msgId: nextMsg, out: false, text: 'Добрый день! Есть минутка обсудить?', date: Math.floor(Date.now() / 1000) }
  messages[c.id].push(m)
  Object.assign(c, { lastMsg: m.text, lastAt: m.date, lastOut: false, unread: true })
  if (c.stage === 'sent') c.stage = 'replied'
  emit('message:new', m); emit('chats:changed')
}, 45000)
