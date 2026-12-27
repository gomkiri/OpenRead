import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { createRouter, createWebHistory } from 'vue-router'
import './styles.css'
import App from './App.vue'
import { readingRoutes, settingsRoute } from './readingRoutes'

const router = createRouter({
  history: createWebHistory(),
  routes: [...readingRoutes, settingsRoute],
})

window.__openReadBack = () => !window.dispatchEvent(new Event('openread-back', { cancelable: true }))
createApp(App).use(createPinia()).use(router).mount('#app')
