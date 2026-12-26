import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import type { Component } from 'vue'
import { createPinia, setActivePinia } from 'pinia'
import type { Pinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import type { RouteRecordRaw, Router } from 'vue-router'
import App from './App.vue'
import { ApiError, api } from './api/client'
import type { User } from './api/types'
import { authGuard, router as appRouter } from './router'

const admin: User = { id: 1, username: 'admin', role: 'admin' }
const reader: User = { id: 2, username: 'reader', role: 'reader' }

function page(label: string, onMount?: () => void): Component {
  return defineComponent({
    mounted: onMount,
    render: () => h('div', label),
  })
}

interface MountHooks {
  library?: () => void
  settings?: () => void
  users?: () => void
}

function makeRouter(hooks: MountHooks = {}): Router {
  const routes: RouteRecordRaw[] = [
    { path: '/login', name: 'login', component: page('login page'), meta: { public: true } },
    { path: '/setup', name: 'setup', component: page('setup page'), meta: { public: true } },
    { path: '/', name: 'library', component: page('library page', hooks.library) },
    { path: '/settings', name: 'settings', component: page('settings page', hooks.settings), meta: { admin: true } },
    { path: '/users', name: 'users', component: page('users page', hooks.users), meta: { admin: true } },
  ]
  const router = createRouter({ history: createMemoryHistory(), routes })
  router.beforeEach(authGuard)
  return router
}

function mockLoggedOut() {
  vi.spyOn(api, 'setupStatus').mockResolvedValue({ needs_setup: false })
  vi.spyOn(api, 'me').mockRejectedValue(new ApiError(401, 'unauthorized'))
}

function mockLoggedIn(user: User) {
  vi.spyOn(api, 'setupStatus').mockResolvedValue({ needs_setup: false })
  vi.spyOn(api, 'me').mockResolvedValue(user)
}

describe('router guard', () => {
  let pinia: Pinia

  beforeEach(() => {
    pinia = createPinia()
    setActivePinia(pinia)
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('redirects an unauthenticated visit to a protected route to /login without rendering it', async () => {
    mockLoggedOut()
    const libraryMounted = vi.fn()
    const router = makeRouter({ library: libraryMounted })

    const wrapper = mount(App, { global: { plugins: [pinia, router] } })
    await flushPromises()

    expect(router.currentRoute.value.name).toBe('login')
    expect(libraryMounted).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('login page')
    expect(wrapper.text()).not.toContain('library page')
    wrapper.unmount()
  })

  it('redirects an unauthenticated user from an admin route to /login', async () => {
    mockLoggedOut()
    const router = makeRouter()

    await router.push('/settings')

    expect(router.currentRoute.value.name).toBe('login')
  })

  it('redirects to /setup when setup is still required, even from /login', async () => {
    vi.spyOn(api, 'setupStatus').mockResolvedValue({ needs_setup: true })
    const me = vi.spyOn(api, 'me')
    const router = makeRouter()

    await router.push('/login')
    expect(router.currentRoute.value.name).toBe('setup')

    await router.push('/settings')
    expect(router.currentRoute.value.name).toBe('setup')
    expect(me).not.toHaveBeenCalled()

    const wrapper = mount(App, { global: { plugins: [pinia, router] } })
    await flushPromises()
    expect(wrapper.text()).toContain('setup page')
    wrapper.unmount()
  })

  it('redirects /setup to /login once setup is complete', async () => {
    mockLoggedOut()
    const router = makeRouter()

    await router.push('/setup')

    expect(router.currentRoute.value.name).toBe('login')
  })

  it('allows a logged-in reader into the library route', async () => {
    mockLoggedIn(reader)
    const libraryMounted = vi.fn()
    const router = makeRouter({ library: libraryMounted })

    await router.push('/')

    expect(router.currentRoute.value.name).toBe('library')
    const wrapper = mount(App, { global: { plugins: [pinia, router] } })
    await flushPromises()
    expect(libraryMounted).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('library page')
    wrapper.unmount()
  })

  it('redirects a non-admin away from admin routes to the library', async () => {
    mockLoggedIn(reader)
    const settingsMounted = vi.fn()
    const usersMounted = vi.fn()
    const router = makeRouter({ settings: settingsMounted, users: usersMounted })

    await router.push('/settings')
    expect(router.currentRoute.value.name).toBe('library')
    await router.push('/users')
    expect(router.currentRoute.value.name).toBe('library')

    const wrapper = mount(App, { global: { plugins: [pinia, router] } })
    await flushPromises()
    expect(settingsMounted).not.toHaveBeenCalled()
    expect(usersMounted).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('library page')
    wrapper.unmount()
  })

  it('allows an admin into admin routes', async () => {
    mockLoggedIn(admin)
    const router = makeRouter()

    await router.push('/settings')
    expect(router.currentRoute.value.name).toBe('settings')
    await router.push('/users')
    expect(router.currentRoute.value.name).toBe('users')
  })

  it('bootstraps the session only once across navigations', async () => {
    const setupStatus = vi.spyOn(api, 'setupStatus').mockResolvedValue({ needs_setup: false })
    const me = vi.spyOn(api, 'me').mockResolvedValue(admin)
    const router = makeRouter()

    await router.push('/')
    await router.push('/settings')
    await router.push('/users')

    expect(setupStatus).toHaveBeenCalledTimes(1)
    expect(me).toHaveBeenCalledTimes(1)
  })

  it('keeps the app usable and bootstraps once when setup-status fails', async () => {
    const setupStatus = vi.spyOn(api, 'setupStatus').mockRejectedValue(new ApiError(500, 'check setup status failed'))
    const me = vi.spyOn(api, 'me').mockRejectedValue(new ApiError(401, 'unauthorized'))
    const router = makeRouter()

    await router.push('/')
    expect(router.currentRoute.value.name).toBe('login')
    await router.push('/settings')
    expect(router.currentRoute.value.name).toBe('login')

    expect(setupStatus).toHaveBeenCalledTimes(1)
    expect(me).toHaveBeenCalledTimes(1)
  })

  it('registers /login and /setup as public routes on the app router', () => {
    expect(appRouter.resolve('/login').name).toBe('login')
    expect(appRouter.resolve('/login').meta.public).toBe(true)
    expect(appRouter.resolve('/setup').name).toBe('setup')
    expect(appRouter.resolve('/setup').meta.public).toBe(true)
  })
})
