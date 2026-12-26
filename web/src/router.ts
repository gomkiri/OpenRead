import { createRouter, createWebHistory } from 'vue-router'
import type { NavigationGuard } from 'vue-router'
import { useAuthStore } from './stores/auth'

declare module 'vue-router' {
  interface RouteMeta {
    public?: boolean
    admin?: boolean
  }
}

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'library', component: () => import('./views/LibraryView.vue') },
    { path: '/book/:id', name: 'reader', component: () => import('./views/ReaderView.vue') },
    { path: '/settings', name: 'settings', component: () => import('./views/SettingsView.vue'), meta: { admin: true } },
    { path: '/users', name: 'users', component: () => import('./views/UsersView.vue'), meta: { admin: true } },
    { path: '/login', name: 'login', component: () => import('./views/LoginView.vue'), meta: { public: true } },
    { path: '/setup', name: 'setup', component: () => import('./views/SetupView.vue'), meta: { public: true } },
  ],
})

export const authGuard: NavigationGuard = async (to) => {
  const auth = useAuthStore()
  if (!auth.checked) await auth.bootstrap()

  if (auth.needsSetup && to.name !== 'setup') return { name: 'setup' }
  if (!auth.needsSetup && to.name === 'setup') return { name: 'login' }
  if (to.meta.public) return true
  const user = auth.user
  if (!user) return { name: 'login' }
  if (to.meta.admin && user.role !== 'admin') return { name: 'library' }
  return true
}

router.beforeEach(authGuard)
