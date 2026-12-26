import { defineStore } from 'pinia'
import { ref, watch } from 'vue'
import { api } from '../api/client'
import type { Preferences } from '../api/types'
import { DEFAULT_LEVEL } from '../lib/levels'
import { useAuthStore } from './auth'

const defaults: Preferences = {
  font_size: 17, line_height: 1.85, para_gap: 1, page_width: 42, theme: 'light', level: DEFAULT_LEVEL,
}

export const usePrefsStore = defineStore('prefs', () => {
  const auth = useAuthStore()
  const prefs = ref({ ...defaults })
  const loaded = ref(false)
  const loadFailed = ref(false)
  const error = ref('')
  let session = 0
  let committed = { ...defaults }
  let pending: Partial<Preferences>[] = []
  let loading: Promise<void> | undefined
  let writes = Promise.resolve()

  function refresh() {
    prefs.value = Object.assign({}, committed, ...pending)
  }

  watch(() => auth.user?.id, () => {
    session++
    pending = []
    loading = undefined
    writes = Promise.resolve()
    committed = { ...defaults }
    loaded.value = false
    loadFailed.value = false
    error.value = ''
    refresh()
  }, { flush: 'sync' })

  function load(): Promise<void> {
    if (loaded.value && !loadFailed.value) return Promise.resolve()
    if (loading) return loading
    const owner = session
    loading = (async () => {
      try {
        const saved = await api.getPreferences()
        if (owner !== session) return
        committed = saved
        loadFailed.value = false
        error.value = ''
        refresh()
      } catch {
        if (owner === session) {
          loadFailed.value = true
          error.value = '阅读偏好加载失败，已使用默认值。'
        }
      } finally {
        if (owner === session) {
          loaded.value = true
          loading = undefined
        }
      }
    })()
    return loading
  }

  function update(patch: Partial<Preferences>): Promise<void> {
    const owner = session
    const change = { ...patch }
    pending.push(change)
    refresh()
    const initialLoad = loading
    writes = writes.then(async () => {
      await initialLoad
      if (owner !== session) return
      try {
        const saved = await api.putPreferences(change)
        if (owner === session) {
          committed = saved
          loadFailed.value = false
          error.value = ''
        }
      } catch {
        if (owner === session) error.value = '阅读偏好保存失败，已恢复上次保存的设置。'
      } finally {
        if (owner === session) {
          pending.shift()
          refresh()
        }
      }
    })
    return writes
  }

  return { prefs, loaded, loadFailed, error, load, update }
})
