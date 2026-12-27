import { isAndroid } from '../platform'
import type {
  BookMeta,
  ChapterContent,
  ChapterMeta,
  Explanation,
  Preferences,
  Progress,
  User,
  WordInfo,
} from './types'

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message)
    this.name = 'ApiError'
  }
}

// Interfaces without index signatures (Progress, Partial<Preferences>) are not
// assignable to Record<string, unknown>, so accept any object as a JSON body.
type Body = object | File | undefined

let onUnauthorized: (() => void) | null = null

/** Registers the callback invoked when the server answers 401. */
export function setUnauthorizedHandler(fn: () => void): void {
  onUnauthorized = fn
}

export async function request<T>(method: string, path: string, body?: Body): Promise<T> {
  const init: RequestInit = { method, credentials: 'same-origin' }
  if (body instanceof File) {
    const form = new FormData()
    form.append('file', body)
    init.body = form
  } else if (body !== undefined) {
    init.headers = { 'Content-Type': 'application/json' }
    init.body = JSON.stringify(body)
  }

  const res = await fetchAPI(path, init)
  if (res.status === 401 && onUnauthorized) onUnauthorized()

  const text = await res.text()
  let parsed: unknown = undefined
  if (text) {
    try { parsed = JSON.parse(text) } catch { parsed = undefined }
  }

  if (!res.ok) {
    const message =
      parsed && typeof parsed === 'object' && 'error' in parsed
        ? String((parsed as { error: unknown }).error)
        : `request failed (${res.status})`
    throw new ApiError(res.status, message)
  }
  return parsed as T
}

export function fetchAPI(path: string, init: RequestInit = {}) {
  if (!isAndroid) return fetch(path, init)

  const target = new URL(path, window.location.origin)
  const token = window.__openReadApiToken
  if (!token || target.origin !== window.location.origin || !target.pathname.startsWith('/api/')) {
    return Promise.reject(new Error('Invalid local API request'))
  }
  const headers = new Headers(init.headers)
  headers.set('X-OpenRead-Token', token)
  return fetch(target.href, { ...init, headers, credentials: 'omit', redirect: 'error' })
}

const settingsPath = isAndroid ? '/api/settings' : '/api/admin/settings'

export const api = {
  setupStatus: () => request<{ needs_setup: boolean }>('GET', '/api/auth/setup-status'),
  setup: (username: string, password: string) => request<{ ok: boolean }>('POST', '/api/auth/setup', { username, password }),
  login: (username: string, password: string) => request<{ ok: boolean }>('POST', '/api/auth/login', { username, password }),
  logout: () => request<{ ok: boolean }>('POST', '/api/auth/logout'),
  me: () => request<User>('GET', '/api/auth/me'),
  books: () => request<BookMeta[]>('GET', '/api/books'),
  importBook: (file: File) => request<{ id: number }>('POST', '/api/books/import', file),
  deleteBook: (id: number) => request<{ ok: boolean }>('DELETE', `/api/books/${id}`),
  toc: (bookId: number) => request<ChapterMeta[]>('GET', `/api/books/${bookId}`),
  chapter: (bookId: number, idx: number) => request<ChapterContent>('GET', `/api/books/${bookId}/chapters/${idx}`),
  coverUrl: (bookId: number) => `/api/books/${bookId}/cover`,
  getProgress: (bookId: number) => request<Progress>('GET', `/api/books/${bookId}/progress`),
  putProgress: (bookId: number, p: Progress) => request<Progress>('PUT', `/api/books/${bookId}/progress`, p),
  lookup: (word: string) => request<WordInfo>('GET', `/api/lookup?word=${encodeURIComponent(word)}`),
  translate: (sentence: string) => request<{ translation: string }>('POST', '/api/translate', { sentence }),
  explain: (sentence: string) => request<Explanation>('POST', '/api/explain', { sentence }),
  getPreferences: () => request<Preferences>('GET', '/api/preferences'),
  putPreferences: (patch: Partial<Preferences>) => request<Preferences>('PUT', '/api/preferences', patch),
  getSettings: () => request<Record<string, string>>('GET', settingsPath),
  putSettings: (patch: Record<string, string | null>) => request<{ ok: boolean }>('PUT', settingsPath, patch),
  listUsers: () => request<User[]>('GET', '/api/admin/users'),
  createUser: (username: string, password: string, role: 'admin' | 'reader') => request<{ ok: boolean }>('POST', '/api/admin/users', { username, password, role }),
  deleteUser: (id: number) => request<{ ok: boolean }>('DELETE', `/api/admin/users/${id}`),
}
