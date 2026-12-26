import { describe, it, expect, vi, afterEach } from 'vitest'
import { ApiError, request } from './client'

describe('request', () => {
  afterEach(() => { vi.unstubAllGlobals() })

  it('throws ApiError with status and message on non-2xx', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(
      JSON.stringify({ error: 'word not found' }), { status: 404, headers: { 'Content-Type': 'application/json' } })))
    await expect(request('GET', '/api/lookup?word=zzz')).rejects.toMatchObject({
      status: 404, message: 'word not found',
    })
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
