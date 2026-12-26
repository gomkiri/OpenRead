import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import type { Pinia } from 'pinia'
import { ApiError, api, request, setUnauthorizedHandler } from '../api/client'
import type { User } from '../api/types'
import { registerUnauthorizedHandler, useAuthStore } from './auth'

const admin: User = { id: 1, username: 'admin', role: 'admin' }

describe('auth store', () => {
  let pinia: Pinia
  let store: ReturnType<typeof useAuthStore>

  beforeEach(() => {
    pinia = createPinia()
    setActivePinia(pinia)
    store = useAuthStore()
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    setUnauthorizedHandler(() => {})
  })

  it('bootstrap marks needs_setup when the server has no users', async () => {
    vi.spyOn(api, 'setupStatus').mockResolvedValue({ needs_setup: true })
    const me = vi.spyOn(api, 'me')
    await store.bootstrap()
    expect(store.needsSetup).toBe(true)
    expect(store.checked).toBe(true)
    expect(store.user).toBeNull()
    expect(me).not.toHaveBeenCalled()
  })

  it('bootstrap loads the current user when a session cookie is valid', async () => {
    vi.spyOn(api, 'setupStatus').mockResolvedValue({ needs_setup: false })
    vi.spyOn(api, 'me').mockResolvedValue(admin)
    await store.bootstrap()
    expect(store.needsSetup).toBe(false)
    expect(store.checked).toBe(true)
    expect(store.user).toEqual(admin)
  })

  it('bootstrap leaves the user logged out when /me returns 401', async () => {
    vi.spyOn(api, 'setupStatus').mockResolvedValue({ needs_setup: false })
    vi.spyOn(api, 'me').mockRejectedValue(new ApiError(401, 'unauthorized'))
    await store.bootstrap()
    expect(store.user).toBeNull()
    expect(store.checked).toBe(true)
  })

  it('bootstrap still completes and stays usable when setup-status fails', async () => {
    vi.spyOn(api, 'setupStatus').mockRejectedValue(new ApiError(500, 'check setup status failed'))
    vi.spyOn(api, 'me').mockRejectedValue(new ApiError(401, 'unauthorized'))
    await store.bootstrap()
    expect(store.checked).toBe(true)
    expect(store.needsSetup).toBe(false)
    expect(store.user).toBeNull()
  })

  it('bootstrap recovers a valid session when setup-status fails', async () => {
    vi.spyOn(api, 'setupStatus').mockRejectedValue(new ApiError(500, 'check setup status failed'))
    vi.spyOn(api, 'me').mockResolvedValue(admin)
    await store.bootstrap()
    expect(store.checked).toBe(true)
    expect(store.user).toEqual(admin)
  })

  it('login stores the user', async () => {
    const login = vi.spyOn(api, 'login').mockResolvedValue({ ok: true })
    vi.spyOn(api, 'me').mockResolvedValue(admin)
    await store.login('admin', 'secret')
    expect(login).toHaveBeenCalledWith('admin', 'secret')
    expect(store.user).toEqual(admin)
  })

  it('login propagates a failure without setting a user', async () => {
    vi.spyOn(api, 'login').mockRejectedValue(new ApiError(401, 'invalid username or password'))
    await expect(store.login('admin', 'wrong')).rejects.toMatchObject({
      status: 401,
      message: 'invalid username or password',
    })
    expect(store.user).toBeNull()
  })

  it('setup creates the admin and stores the user', async () => {
    const setup = vi.spyOn(api, 'setup').mockResolvedValue({ ok: true })
    vi.spyOn(api, 'me').mockResolvedValue(admin)
    store.needsSetup = true
    await store.setup('admin', 'secret')
    expect(setup).toHaveBeenCalledWith('admin', 'secret')
    expect(store.user).toEqual(admin)
    expect(store.needsSetup).toBe(false)
  })

  it('setup clears needsSetup before /me so a /me failure cannot wedge the guard', async () => {
    vi.spyOn(api, 'setup').mockResolvedValue({ ok: true })
    vi.spyOn(api, 'me').mockRejectedValue(new ApiError(500, 'me failed'))
    store.needsSetup = true
    await expect(store.setup('admin', 'secret')).rejects.toMatchObject({
      status: 500,
      message: 'me failed',
    })
    expect(store.needsSetup).toBe(false)
    expect(store.user).toBeNull()
  })

  it('logout clears the user', async () => {
    const logout = vi.spyOn(api, 'logout').mockResolvedValue({ ok: true })
    store.user = admin
    await store.logout()
    expect(logout).toHaveBeenCalled()
    expect(store.user).toBeNull()
  })

  it('logout clears the user even when the request fails', async () => {
    vi.spyOn(api, 'logout').mockRejectedValue(new ApiError(500, 'logout failed'))
    store.user = admin
    await store.logout()
    expect(store.user).toBeNull()
  })

  it('the 401 handler clears the user and is idempotent', async () => {
    store.user = admin
    store.checked = true
    registerUnauthorizedHandler(pinia)
    vi.stubGlobal('fetch', vi.fn(async () => new Response(
      JSON.stringify({ error: 'unauthorized' }),
      { status: 401, headers: { 'Content-Type': 'application/json' } },
    )))

    await expect(request('GET', '/api/auth/me')).rejects.toBeInstanceOf(ApiError)
    expect(store.user).toBeNull()

    // A second 401 while already logged out must be harmless.
    await expect(request('GET', '/api/auth/me')).rejects.toBeInstanceOf(ApiError)
    expect(store.user).toBeNull()
    expect(store.checked).toBe(true)
  })
})
