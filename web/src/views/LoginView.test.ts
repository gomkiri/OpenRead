import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import type { Pinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import type { Router } from 'vue-router'
import { ApiError, api, request, setUnauthorizedHandler } from '../api/client'
import type { User } from '../api/types'
import { registerUnauthorizedHandler, useAuthStore } from '../stores/auth'
import LoginView from './LoginView.vue'

const admin: User = { id: 1, username: 'admin', role: 'admin' }

function makeRouter(): Router {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/login', name: 'login', component: LoginView },
      { path: '/', name: 'library', component: { render: () => 'library page' } },
    ],
  })
}

async function submitLogin(wrapper: VueWrapper, username: string, password: string) {
  await wrapper.find('#username').setValue(username)
  await wrapper.find('#password').setValue(password)
  await wrapper.find('form').trigger('submit')
  await flushPromises()
}

describe('LoginView', () => {
  let pinia: Pinia
  let router: Router

  beforeEach(async () => {
    pinia = createPinia()
    setActivePinia(pinia)
    router = makeRouter()
    await router.push('/login')
    await router.isReady()
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    setUnauthorizedHandler(() => {})
  })

  it('shows the error message when login fails', async () => {
    vi.spyOn(api, 'login').mockRejectedValue(new ApiError(401, 'invalid username or password'))
    const wrapper = mount(LoginView, { global: { plugins: [pinia, router] } })

    await submitLogin(wrapper, 'admin', 'wrong')

    expect(wrapper.find('[role="alert"]').text()).toBe('invalid username or password')
    wrapper.unmount()
  })

  it('does not navigate when login fails', async () => {
    vi.spyOn(api, 'login').mockRejectedValue(new ApiError(401, 'invalid username or password'))
    const push = vi.spyOn(router, 'push')
    const replace = vi.spyOn(router, 'replace')
    const wrapper = mount(LoginView, { global: { plugins: [pinia, router] } })

    await submitLogin(wrapper, 'admin', 'wrong')

    expect(push).not.toHaveBeenCalled()
    expect(replace).not.toHaveBeenCalled()
    expect(router.currentRoute.value.name).toBe('login')
    wrapper.unmount()
  })

  it('logs in and navigates to the library', async () => {
    const login = vi.spyOn(api, 'login').mockResolvedValue({ ok: true })
    vi.spyOn(api, 'me').mockResolvedValue(admin)
    const wrapper = mount(LoginView, { global: { plugins: [pinia, router] } })

    await submitLogin(wrapper, 'admin', 'secret')

    expect(login).toHaveBeenCalledWith('admin', 'secret')
    expect(useAuthStore().user).toEqual(admin)
    expect(router.currentRoute.value.path).toBe('/')
    wrapper.unmount()
  })

  it('disables submit while a request is in flight and ignores a second submit', async () => {
    let resolveLogin!: (value: { ok: boolean }) => void
    const login = vi.spyOn(api, 'login').mockImplementation(
      () => new Promise((resolve) => { resolveLogin = resolve }),
    )
    vi.spyOn(api, 'me').mockResolvedValue(admin)
    const wrapper = mount(LoginView, { global: { plugins: [pinia, router] } })

    await wrapper.find('#username').setValue('admin')
    await wrapper.find('#password').setValue('secret')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    const button = wrapper.find('button[type="submit"]')
    expect(button.attributes('disabled')).toBeDefined()
    await wrapper.find('form').trigger('submit')
    expect(login).toHaveBeenCalledTimes(1)

    resolveLogin({ ok: true })
    await flushPromises()

    expect(login).toHaveBeenCalledTimes(1)
    expect(button.attributes('disabled')).toBeUndefined()
    expect(router.currentRoute.value.path).toBe('/')
    wrapper.unmount()
  })

  it('does not render a create-admin link', () => {
    const wrapper = mount(LoginView, { global: { plugins: [pinia, router] } })
    expect(wrapper.text()).not.toContain('创建管理员')
    expect(wrapper.find('a[href="/setup"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('keeps the error message and stays put when a failed login fires the global 401 handler', async () => {
    registerUnauthorizedHandler(pinia)
    const fetchMock = vi.fn(async () => new Response(
      JSON.stringify({ error: 'invalid username or password' }),
      { status: 401, headers: { 'Content-Type': 'application/json' } },
    ))
    vi.stubGlobal('fetch', fetchMock)
    const push = vi.spyOn(router, 'push')
    const replace = vi.spyOn(router, 'replace')
    const wrapper = mount(LoginView, { global: { plugins: [pinia, router] } })

    await submitLogin(wrapper, 'admin', 'wrong')

    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[role="alert"]').text()).toBe('invalid username or password')
    expect(router.currentRoute.value.name).toBe('login')
    expect(push).not.toHaveBeenCalled()
    expect(replace).not.toHaveBeenCalled()
    expect(useAuthStore().user).toBeNull()

    // Idempotent: another 401 while the error is on screen leaves the route
    // and the visible message untouched.
    await expect(request('GET', '/api/auth/me')).rejects.toBeInstanceOf(ApiError)
    expect(wrapper.find('[role="alert"]').text()).toBe('invalid username or password')
    expect(router.currentRoute.value.name).toBe('login')
    expect(push).not.toHaveBeenCalled()
    expect(replace).not.toHaveBeenCalled()
    wrapper.unmount()
  })
})
