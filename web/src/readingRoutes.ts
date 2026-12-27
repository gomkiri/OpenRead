import type { RouteRecordRaw } from 'vue-router'

export const readingRoutes: RouteRecordRaw[] = [
  { path: '/', name: 'library', component: () => import('./views/LibraryView.vue') },
  { path: '/book/:id', name: 'reader', component: () => import('./views/ReaderView.vue') },
]

export const settingsRoute = {
  path: '/settings', name: 'settings', component: () => import('./views/SettingsView.vue'),
}
