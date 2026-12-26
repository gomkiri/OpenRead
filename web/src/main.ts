import { createApp } from 'vue'
import { createPinia } from 'pinia'
import './styles.css'
import App from './App.vue'
import { router } from './router'
import { registerUnauthorizedHandler } from './stores/auth'

const pinia = createPinia()
const app = createApp(App).use(pinia)
registerUnauthorizedHandler(pinia)
app.use(router).mount('#app')
