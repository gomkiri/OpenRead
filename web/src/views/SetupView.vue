<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'

const auth = useAuthStore()
const router = useRouter()

const username = ref('')
const password = ref('')
const confirmPassword = ref('')
const error = ref('')
const submitting = ref(false)

async function submit() {
  if (submitting.value) return
  error.value = ''
  if (password.value !== confirmPassword.value) {
    error.value = '两次输入的密码不一致'
    return
  }
  submitting.value = true
  try {
    await auth.setup(username.value, password.value)
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
    return
  } finally {
    submitting.value = false
  }
  await router.push('/')
}
</script>

<template>
  <main class="auth-page">
    <div class="auth-card">
      <h1 class="auth-title">创建管理员</h1>
      <p class="auth-subtitle">此实例还没有任何账号，请先创建管理员账号。</p>
      <form @submit.prevent="submit">
        <div class="field">
          <label for="username">用户名</label>
          <input
            id="username"
            v-model="username"
            name="username"
            type="text"
            autocomplete="username"
            required
          />
        </div>
        <div class="field">
          <label for="password">密码</label>
          <input
            id="password"
            v-model="password"
            name="password"
            type="password"
            autocomplete="new-password"
            required
          />
        </div>
        <div class="field">
          <label for="confirm-password">确认密码</label>
          <input
            id="confirm-password"
            v-model="confirmPassword"
            name="confirm_password"
            type="password"
            autocomplete="new-password"
            required
          />
        </div>
        <p v-if="error" class="auth-error" role="alert">{{ error }}</p>
        <button type="submit" :disabled="submitting">
          {{ submitting ? '创建中…' : '创建管理员' }}
        </button>
      </form>
    </div>
  </main>
</template>

<style scoped>
.auth-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: var(--gh-canvas-subtle);
  font-family: var(--font-ui);
}

.auth-card {
  width: 100%;
  max-width: 340px;
  padding: 24px;
  background: var(--gh-canvas);
  border: 1px solid var(--gh-border);
  border-radius: 6px;
}

.auth-title {
  margin: 0 0 4px;
  font-size: 20px;
  font-weight: 600;
  color: var(--gh-fg);
}

.auth-subtitle {
  margin: 0 0 20px;
  font-size: 14px;
  color: var(--gh-fg-muted);
}

.field {
  margin-bottom: 16px;
}

.field label {
  display: block;
  margin-bottom: 6px;
  font-size: 14px;
  font-weight: 500;
  color: var(--gh-fg);
}

.field input {
  width: 100%;
  min-height: 44px;
  padding: 8px 12px;
  font-family: var(--font-ui);
  font-size: 16px;
  color: var(--gh-fg);
  background: var(--gh-canvas);
  border: 1px solid var(--gh-border);
  border-radius: 6px;
}

.field input:focus {
  outline: 2px solid var(--gh-accent);
  outline-offset: -1px;
  border-color: var(--gh-accent);
}

.auth-error {
  margin: 0 0 16px;
  padding: 8px 12px;
  font-size: 14px;
  color: var(--gh-danger);
  background: var(--gh-canvas-subtle);
  border: 1px solid var(--gh-danger);
  border-radius: 6px;
}

button {
  width: 100%;
  min-height: 44px;
  padding: 8px 16px;
  font-family: var(--font-ui);
  font-size: 14px;
  font-weight: 600;
  color: var(--gh-canvas);
  background: var(--gh-accent);
  border: 1px solid transparent;
  border-radius: 6px;
  cursor: pointer;
}

button:disabled {
  opacity: 0.6;
  cursor: default;
}
</style>
