const TOKEN_KEY = 'huistaak_token'
const MEMBER_KEY = 'huistaak_member'

export function getToken() {
  return localStorage.getItem(TOKEN_KEY) || ''
}
export function setToken(v) {
  localStorage.setItem(TOKEN_KEY, v.trim())
}
export function getMember() {
  try {
    return JSON.parse(localStorage.getItem(MEMBER_KEY)) || null
  } catch {
    return null
  }
}
export function setMember(m) {
  if (m) localStorage.setItem(MEMBER_KEY, JSON.stringify(m))
  else localStorage.removeItem(MEMBER_KEY)
}

async function request(method, path, body) {
  const headers = { 'Content-Type': 'application/json' }
  const token = getToken()
  if (token) headers['Authorization'] = 'Bearer ' + token
  const member = getMember()
  if (member) headers['X-Huistaak-Member'] = String(member.id)
  headers['X-Huistaak-Source'] = 'web'
  const res = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body)
  })
  if (!res.ok) {
    let msg = res.statusText
    try {
      const err = await res.json()
      if (err.error) msg = err.error
    } catch {}
    throw new Error(msg)
  }
  if (res.status === 204) return null
  const ct = res.headers.get('content-type') || ''
  return ct.includes('json') ? res.json() : res.text()
}

export const api = {
  get: (p) => request('GET', p),
  post: (p, b) => request('POST', p, b),
  patch: (p, b) => request('PATCH', p, b),
  del: (p) => request('DELETE', p)
}

export function fmtDue(iso) {
  const d = new Date(iso)
  const now = new Date()
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  const due = new Date(d.getFullYear(), d.getMonth(), d.getDate())
  const diff = Math.round((due - today) / 86400000)
  const time = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  if (diff === 0) return 'vandaag om ' + time
  if (diff === 1) return 'morgen om ' + time
  if (diff === -1) return 'gisteren'
  if (diff < 0) return Math.abs(diff) + ' dagen overtijd'
  return 'over ' + diff + ' dagen'
}
