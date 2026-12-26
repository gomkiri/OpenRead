import { describe, it, expect, vi, afterEach } from 'vitest'
import { ApiError, request, setUnauthorizedHandler } from './client'

describe('request', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    setUnauthorizedHandler(() => {})
  })

  it('throws ApiError with status and message on non-2xx', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(
      JSON.stringify({ error: 'word not found' }), { status: 404, headers: { 'Content-Type': 'application/json' } })))
    await expect(request('GET', '/api/lookup?word=zzz')).rejects.toBeInstanceOf(ApiError)
    await expect(request('GET', '/api/lookup?word=zzz')).rejects.toMatchObject({
      status: 404, message: 'word not found',
    })
  })

  it('falls back to a generic message when the error body is not JSON', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(
      '<html>Bad Gateway</html>', { status: 502, headers: { 'Content-Type': 'text/html' } })))
    await expect(request('GET', '/api/lookup?word=zzz')).rejects.toBeInstanceOf(ApiError)
    await expect(request('GET', '/api/lookup?word=zzz')).rejects.toMatchObject({
      status: 502, message: 'request failed (502)',
    })
  })

  it('invokes the unauthorized handler once on 401 but not on 404 or 403', async () => {
    const onUnauthorized = vi.fn()
    setUnauthorizedHandler(onUnauthorized)
    const errRes = (status: number) => new Response(
      JSON.stringify({ error: 'nope' }), { status, headers: { 'Content-Type': 'application/json' } })

    vi.stubGlobal('fetch', vi.fn(async () => errRes(401)))
    await expect(request('GET', '/api/auth/me')).rejects.toBeInstanceOf(ApiError)
    expect(onUnauthorized).toHaveBeenCalledTimes(1)

    onUnauthorized.mockClear()
    for (const status of [404, 403]) {
      vi.stubGlobal('fetch', vi.fn(async () => errRes(status)))
      await expect(request('GET', '/api/auth/me')).rejects.toBeInstanceOf(ApiError)
    }
    expect(onUnauthorized).not.toHaveBeenCalled()
  })

  it('sends JSON body with content-type header', async () => {
    const spy = vi.fn(async () => new Response('{"ok":true}', { status: 200 }))
    vi.stubGlobal('fetch', spy)
    await request('POST', '/api/translate', { sentence: 'hi' })
    const [, init] = spy.mock.calls[0] as any
    expect(init.method).toBe('POST')
    expect(init.body).toBe(JSON.stringify({ sentence: 'hi' }))
    expect(init.headers['Content-Type']).toBe('application/json')
    expect(init.credentials).toBe('same-origin')
  })

  it('does not send a body on GET', async () => {
    const spy = vi.fn(async () => new Response('[]', { status: 200 }))
    vi.stubGlobal('fetch', spy)
    await request('GET', '/api/books')
    const [, init] = spy.mock.calls[0] as any
    expect(init.body).toBeUndefined()
  })
})
