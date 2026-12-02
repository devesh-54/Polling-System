export const API_URL = (import.meta.env.VITE_API_URL || 'http://localhost:8080').replace(/\/+$/, '')
export const WS_URL = (import.meta.env.VITE_WS_URL || 'ws://localhost:8080').replace(/\/+$/, '')

const TOKEN_KEY = 'livepoll_token'
const USER_KEY = 'livepoll_user'
const VOTER_KEY = 'livepoll_voter_id'

export function getToken() {
  return localStorage.getItem(TOKEN_KEY) || ''
}

export function setAuth(token, user) {
  localStorage.setItem(TOKEN_KEY, token)
  localStorage.setItem(USER_KEY, JSON.stringify(user))
}

export function clearAuth() {
  localStorage.removeItem(TOKEN_KEY)
  localStorage.removeItem(USER_KEY)
}

export function getStoredUser() {
  try {
    const raw = localStorage.getItem(USER_KEY)
    return raw ? JSON.parse(raw) : null
  } catch {
    return null
  }
}

// voter_id is generated once using crypto.randomUUID() and treated as a secret
// (never sent in REST URLs; only in request body, X-Voter-ID header, or WS query).
export function getVoterId() {
  let id = localStorage.getItem(VOTER_KEY)
  if (!id) {
    id = crypto.randomUUID()
    localStorage.setItem(VOTER_KEY, id)
  }
  return id
}

let firstRequestDone = false

function emitWaking(waking) {
  if (typeof window !== 'undefined') {
    window.dispatchEvent(new CustomEvent('livepoll:waking', { detail: waking }))
  }
}

async function fetchWithRetry(url, init, retries = 2) {
  try {
    return await fetch(url, init)
  } catch (err) {
    if (retries > 0) {
      await new Promise((r) => setTimeout(r, 2000))
      return fetchWithRetry(url, init, retries - 1)
    }
    throw err
  }
}

export async function request(path, { method = 'GET', body, headers = {}, auth = false } = {}) {
  const finalHeaders = { ...headers }
  if (auth) {
    const token = getToken()
    if (token) {
      finalHeaders.Authorization = `Bearer ${token}`
    }
  }

  let finalBody = body
  if (body && !(body instanceof FormData)) {
    finalHeaders['Content-Type'] = 'application/json'
    finalBody = JSON.stringify(body)
  }

  let wakeTimer = null
  if (!firstRequestDone) {
    wakeTimer = setTimeout(() => emitWaking(true), 3000)
  }

  let res
  try {
    res = await fetchWithRetry(`${API_URL}${path}`, {
      method,
      headers: finalHeaders,
      body: finalBody,
    })
  } finally {
    if (wakeTimer) clearTimeout(wakeTimer)
    firstRequestDone = true
    emitWaking(false)
  }

  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    if (res.status === 401 && auth) {
      clearAuth()
      if (window.location.pathname !== '/login') {
        window.location.assign('/login?expired=1')
      }
    }
    const err = new Error(data.error || `Request failed (${res.status})`)
    err.status = res.status
    throw err
  }
  return data
}

export const authApi = {
  signup: (name, email, password) =>
    request('/api/auth/signup', { method: 'POST', body: { name, email, password } }),
  login: (email, password) =>
    request('/api/auth/login', { method: 'POST', body: { email, password } }),
  me: () => request('/api/me', { auth: true }),
  wsTicket: () => request('/api/ws-ticket', { method: 'POST', auth: true }),
}
