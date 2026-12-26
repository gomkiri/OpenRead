import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import type { Pinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import type { Router } from 'vue-router'
import { ApiError, api, setUnauthorizedHandler } from '../api/client'
import type { User } from '../api/types'
import { useAuthStore } from '../stores/auth'
import SetupView from './SetupView.vue'

const admin: User = { id: 1, username: 'admin', role: 'admin' }

function makeRouter(): Router {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/setup', name: 'setup', component: SetupView },
      { path: '/login', name: 'login', component: { render: () => 'login page' } },
      { path: '/', name: 'library', component: { render: () => 'library page' } },
    ],
  })
}

async function submitSetup(wrapper: VueWrapper, username: string, password: string, confirm: string) {
  await wrapper.find('#username').setValue(username)
  await wrapper.find('#password').setValue(password)
  await wrapper.find('#confirm-password').setValue(confirm)
  await wrapper.find('form').trigger('submit')
  await flushPromises()
}

describe('SetupView', () => {
  let pinia: Pinia
  let router: Router

  beforeEach(async () => {
    pinia = createPinia()
    setActivePinia(pinia)
    router = makeRouter()
    await router.push('/setup')
    await router.isReady()
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    setUnauthorizedHandler(() => {})
  })

  it('rejects mismatched passwords without calling setup', async () => {
    const setup = vi.spyOn(api, 'setup')
    const wrapper = mount(SetupView, { global: { plugins: [pinia, router] } })

    await submitSetup(wrapper, 'admin', 'secret', 'other')

    expect(wrapper.find('[role="alert"]').text()).toBe('两次输入的密码不一致')
    expect(setup).not.toHaveBeenCalled()
    expect(router.currentRoute.value.name).toBe('setup')
    wrapper.unmount()
  })

  it('creates the admin, logs in and enters the library', async () => {
    const setup = vi.spyOn(api, 'setup').mockResolvedValue({ ok: true })
    vi.spyOn(api, 'me').mockResolvedValue(admin)
    const wrapper = mount(SetupView, { global: { plugins: [pinia, router] } })

    await submitSetup(wrapper, 'admin', 'secret', 'secret')

    expect(setup).toHaveBeenCalledWith('admin', 'secret')
    expect(useAuthStore().user).toEqual(admin)
    expect(router.currentRoute.value.path).toBe('/')
    wrapper.unmount()
  })

  it('disables submit while a request is in flight and ignores a second submit', async () => {
    let resolveSetup!: (value: { ok: boolean }) => void
    const setup = vi.spyOn(api, 'setup').mockImplementation(
      () => new Promise((resolve) => { resolveSetup = resolve }),
    )
    vi.spyOn(api, 'me').mockResolvedValue(admin)
    const wrapper = mount(SetupView, { global: { plugins: [pinia, router] } })

    await wrapper.find('#username').setValue('admin')
    await wrapper.find('#password').setValue('secret')
    await wrapper.find('#confirm-password').setValue('secret')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    const button = wrapper.find('button[type="submit"]')
    expect(button.attributes('disabled')).toBeDefined()
    await wrapper.find('form').trigger('submit')
    expect(setup).toHaveBeenCalledTimes(1)

    resolveSetup({ ok: true })
    await flushPromises()

    expect(setup).toHaveBeenCalledTimes(1)
    expect(button.attributes('disabled')).toBeUndefined()
    expect(router.currentRoute.value.path).toBe('/')
    wrapper.unmount()
  })

  it('shows the backend error message when setup fails', async () => {
    vi.spyOn(api, 'setup').mockRejectedValue(new ApiError(409, 'admin already exists'))
    const push = vi.spyOn(router, 'push')
    const wrapper = mount(SetupView, { global: { plugins: [pinia, router] } })

    await submitSetup(wrapper, 'admin', 'secret', 'secret')

    expect(wrapper.find('[role="alert"]').text()).toBe('admin already exists')
    expect(push).not.toHaveBeenCalled()
    expect(router.currentRoute.value.name).toBe('setup')
    wrapper.unmount()
  })
})
