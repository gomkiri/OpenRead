import { defineStore } from 'pinia'
import type { Pinia } from 'pinia'
import { api, setUnauthorizedHandler } from '../api/client'
import type { User } from '../api/types'

export const useAuthStore = defineStore('auth', {
  state: () => ({
    user: null as User | null,
    checked: false,
    needsSetup: false,
  }),
  actions: {
    async bootstrap() {
      try {
        const status = await api.setupStatus()
        this.needsSetup = status.needs_setup
        if (status.needs_setup) {
          this.checked = true
          return
        }
      } catch {
        this.needsSetup = false
      }
      try {
        this.user = await api.me()
      } catch {
        this.user = null
      }
      this.checked = true
    },
    async login(username: string, password: string) {
      await api.login(username, password)
      this.user = await api.me()
    },
    async setup(username: string, password: string) {
      await api.setup(username, password)
      // The account now exists and the session cookie is set. Clear the flag
      // before /me so a failed /me call cannot leave the guard forcing /setup
      // (retrying setup would then get 409 forever until a reload).
      this.needsSetup = false
      this.user = await api.me()
    },
    async logout() {
      try { await api.logout() } catch { /* ignore */ }
      this.user = null
    },
  },
})

/**
 * Wires the API client's global 401 callback to the auth store.
 *
 * A 401 is not only an expired session: the backend also answers a failed
 * login with 401, so this callback runs while the login page is displaying
 * its error. It is therefore idempotent and only clears the cached user — it
 * never navigates and never touches view state (such as the login form's
 * message). Route access is enforced by the router guard instead.
 */
export function registerUnauthorizedHandler(pinia?: Pinia): void {
  setUnauthorizedHandler(() => {
    const auth = useAuthStore(pinia)
    if (auth.user !== null) auth.user = null
  })
}
