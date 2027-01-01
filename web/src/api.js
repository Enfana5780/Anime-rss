const BASE = import.meta.env.VITE_API_BASE || '/app/animerss/api'

async function request(path, options = {}) {
  const opts = { ...options, headers: { ...(options.headers || {}) } }
  opts.headers['X-Requested-With'] = 'XMLHttpRequest'
  if (opts.body && typeof opts.body !== 'string' && !(opts.body instanceof FormData)) {
    opts.body = JSON.stringify(opts.body)
    opts.headers['Content-Type'] = 'application/json'
  }
  const res = await fetch(BASE + path, opts)
  const text = await res.text()
  let data = null
  try { data = text ? JSON.parse(text) : null } catch {
    if (res.ok) throw new Error('接口未返回有效数据，请检查登录状态并刷新页面')
    data = text
  }
  if (!res.ok) {
    const err = new Error(data?.message || data?.error || `请求失败 (${res.status})`)
    err.status = res.status
    err.data = data
    throw err
  }
  return data
}

// Bound reads including response bodies. Leave write operations independent
// so a long download or import isn't reported as cancelled midway.
const pendingReads = new Map()
function get(path) {
  const local = ['/status', '/settings', '/templates', '/downloaders', '/paths/authorized'].includes(path)
  const season = path.startsWith('/season?')
  const share = season || local
  if (share && pendingReads.has(path)) return pendingReads.get(path)
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), local ? 10000 : season ? 22000 : 75000)
  const promise = request(path, { signal: controller.signal })
    .catch(err => {
      if (controller.signal.aborted) throw new Error('读取超时，请稍后刷新')
      throw err
    })
    .finally(() => {
      clearTimeout(timer)
      if (share) pendingReads.delete(path)
    })
  if (share) pendingReads.set(path, promise)
  return promise
}

export const api = {
  get,
  post: (p, body) => request(p, { method: 'POST', body }),
  put: (p, body) => request(p, { method: 'PUT', body }),
  del: (p) => request(p, { method: 'DELETE' }),
}

const beijing = new Intl.DateTimeFormat('sv-SE', {
  timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
})

export function formatTime(value) {
  if (!value) return '—'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return value
  return beijing.format(d)
}

export function formatSize(bytes) {
  if (!bytes) return '—'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  let n = Number(bytes)
  while (n >= 1024 && i < units.length - 1) { n /= 1024; i++ }
  return `${n.toFixed(n >= 10 || i === 0 ? 0 : 1)} ${units[i]}`
}

export function coverURL(id) {
  return `${BASE}/covers/${id}`
}

export const statusText = {
  airing: '连载中',
  hiatus: '疑似停更',
  finished: '已完结',
  archived: '已归档',
}

export const scheduleText = {
  DAILY: '日常',
  ARMED: '高频窗口',
  MEDIUM: '中频窗口',
  MISSED: '本周停更',
  FOUND: '本周已更新',
  HIATUS: '疑似停更',
}

export const downloadStatusText = {
  pending: '待推送',
  sent: '已推送',
  failed: '失败',
  skipped: '跳过',
  duplicate: '重复',
  completed: '已完成',
}
