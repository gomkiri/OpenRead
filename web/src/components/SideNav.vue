<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { isAndroid } from '../platform'

defineProps<{ admin: boolean }>()
const emit = defineEmits<{ close: []; navigate: [name: string]; logout: [] }>()
const auth = isAndroid ? null : useAuthStore()
const router = useRouter()
const dialog = ref<HTMLDialogElement | null>(null)
const signingOut = ref(false)

function closeOnBack(event: Event) {
  event.preventDefault()
  emit('close')
}

onMounted(() => {
  dialog.value?.showModal()
  if (isAndroid) window.addEventListener('openread-back', closeOnBack)
})
onBeforeUnmount(() => {
  if (isAndroid) window.removeEventListener('openread-back', closeOnBack)
  dialog.value?.close()
})

async function logout() {
  if (!auth || signingOut.value) return
  signingOut.value = true
  try {
    await auth.logout()
    emit('logout')
    await router.replace({ name: 'login' })
    emit('close')
  } finally {
    signingOut.value = false
  }
}
</script>

<template>
  <dialog
    ref="dialog"
    class="side-nav"
    aria-labelledby="nav-title"
    @click.self="emit('close')"
    @cancel.prevent="emit('close')"
  >
    <div class="nav-content">
      <header>
        <h2 id="nav-title">OpenRead</h2>
        <button type="button" aria-label="关闭导航" @click="emit('close')">×</button>
      </header>
      <nav aria-label="全局导航">
        <h3>阅读</h3>
        <RouterLink :to="{ name: 'library' }" @click="emit('navigate', 'library')">书架</RouterLink>
        <template v-if="isAndroid">
          <RouterLink :to="{ name: 'settings' }" @click="emit('navigate', 'settings')">设置</RouterLink>
        </template>
        <template v-else-if="admin">
          <h3>管理</h3>
          <RouterLink :to="{ name: 'settings' }" @click="emit('navigate', 'settings')">设置</RouterLink>
          <RouterLink :to="{ name: 'users' }" @click="emit('navigate', 'users')">账号管理</RouterLink>
        </template>
      </nav>
      <footer v-if="auth?.user">
        <div>
          <strong>{{ auth.user.username }}</strong>
          <p>{{ auth.user.role === 'admin' ? '管理员' : '读者' }}</p>
        </div>
        <button type="button" :disabled="signingOut" @click="logout">退出登录</button>
      </footer>
    </div>
  </dialog>
</template>

<style scoped>
.side-nav {
  position: fixed;
  inset: 0 auto 0 0;
  width: min(320px, 90vw);
  max-width: none;
  height: 100%;
  max-height: none;
  margin: 0;
  padding: 0;
  border: 0;
  color: var(--gh-fg);
  background: var(--gh-bg);
}
.side-nav::backdrop { background: rgb(31 35 40 / 40%); }
.nav-content { display: flex; flex-direction: column; min-height: 100%; padding: 12px; }
header, footer { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
h2 { margin: 0; font-size: 20px; }
h3 { margin: 16px 8px 4px; color: var(--gh-fg-muted); font-size: 13px; }
nav a {
  display: flex;
  align-items: center;
  min-height: 44px;
  padding: 6px 8px;
  color: inherit;
  text-decoration: none;
  border-radius: 6px;
}
nav a:hover { background: var(--gh-canvas); }
nav a.router-link-exact-active { color: var(--gh-accent); background: var(--gh-accent-muted); }
footer { margin-top: auto; border-top: 1px solid var(--gh-border-muted); padding: 12px 0 0; }
footer div { min-width: 0; overflow-wrap: anywhere; }
footer p { margin: 2px 0 0; color: var(--gh-fg-muted); font-size: 13px; }
button {
  min-width: 44px;
  min-height: 44px;
  flex: none;
  border: 1px solid var(--gh-border);
  border-radius: 6px;
  padding: 0 8px;
  background: var(--gh-bg);
  color: var(--gh-fg);
  font: inherit;
  cursor: pointer;
}
</style>
