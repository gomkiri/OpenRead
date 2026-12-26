import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api } from '../api/client'
import type { Preferences } from '../api/types'
import { useAuthStore } from './auth'
import { usePrefsStore } from './prefs'

const defaults: Preferences = {
  font_size: 17, line_height: 1.85, para_gap: 1, page_width: 42, theme: 'light', level: 'cet4',
}

describe('reading preferences', () => {
  beforeEach(() => setActivePinia(createPinia()))
  afterEach(() => vi.restoreAllMocks())

  it('loads the signed-in account settings and clears them when the account changes', async () => {
    vi.spyOn(api, 'getPreferences').mockResolvedValue({ ...defaults, font_size: 24, theme: 'sepia' })
    const auth = useAuthStore()
    const store = usePrefsStore()
    auth.user = { id: 1, username: 'one', role: 'reader' }
    await store.load()
    expect(store.prefs).toMatchObject({ font_size: 24, theme: 'sepia' })
    expect(store.loaded).toBe(true)

    auth.user = { id: 2, username: 'two', role: 'reader' }
    expect(store.prefs).toEqual(defaults)
    expect(store.loaded).toBe(false)
  })

  it('applies changes immediately and sends partial updates in order, even after a failure', async () => {
    const put = vi.spyOn(api, 'putPreferences')
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce({ ...defaults, level: 'cet6' })
    const store = usePrefsStore()
    const fontSave = store.update({ font_size: 22 })
    const levelSave = store.update({ level: 'cet6' })
    expect(store.prefs).toMatchObject({ font_size: 22, level: 'cet6' })
    await fontSave
    expect(store.prefs).toMatchObject({ font_size: 17, level: 'cet6' })
    await levelSave
    expect(put.mock.calls).toEqual([[{ font_size: 22 }], [{ level: 'cet6' }]])
    expect(store.prefs).toEqual({ ...defaults, level: 'cet6' })
  })
})
