<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api } from '../api/client'
import type { User } from '../api/types'
import AdminPage from '../components/AdminPage.vue'

const users = ref<User[]>([])
const loaded = ref(false)
const busy = ref(false)
const listError = ref('')
const createError = ref('')
const username = ref('')
const password = ref('')
const role = ref<User['role']>('reader')

async function loadUsers() {
  listError.value = ''
  try {
    users.value = await api.listUsers()
    loaded.value = true
  } catch {
    listError.value = '账号列表加载失败。'
  }
}

async function create() {
  if (busy.value || !username.value.trim() || !password.value) return
  busy.value = true
  createError.value = ''
  try {
    await api.createUser(username.value.trim(), password.value, role.value)
    username.value = ''
    password.value = ''
    role.value = 'reader'
    await loadUsers()
  } catch {
    createError.value = '创建账号失败。请检查用户名是否已被使用，以及密码是否符合要求。'
  } finally {
    busy.value = false
  }
}

async function remove(user: User) {
  if (busy.value || !window.confirm(`删除账号「${user.username}」？其阅读进度和偏好也会被移除。`)) return
  busy.value = true
  listError.value = ''
  try {
    await api.deleteUser(user.id)
    users.value = users.value.filter(({ id }) => id !== user.id)
    await loadUsers()
  } catch (cause) {
    const message = cause instanceof Error ? cause.message : ''
    const knownErrors: Record<string, string> = {
      'cannot delete your own account': '无法删除当前登录的账号。',
      'cannot delete the last administrator': '无法删除最后一个管理员。',
      'user not found': '该账号已不存在，请刷新列表。',
    }
    listError.value = knownErrors[message] ?? '删除账号失败，请重试。'
  } finally {
    busy.value = false
  }
}

onMounted(loadUsers)
</script>

<template>
  <AdminPage title="账号管理">
    <section class="admin-card" aria-labelledby="users-title">
      <h2 id="users-title">现有账号</h2>
      <p v-if="listError" class="admin-error" role="alert">
        {{ listError }} <button type="button" class="admin-button" :disabled="busy" @click="loadUsers">刷新列表</button>
      </p>
      <p v-else-if="!loaded" role="status">正在加载账号…</p>
      <ul>
        <li v-for="user in users" :key="user.id">
          <span class="user-name">{{ user.username }}</span>
          <span class="user-role">{{ user.role === 'admin' ? '管理员' : '读者' }}</span>
          <button type="button" class="admin-button danger" :disabled="busy" :aria-label="`删除 ${user.username}`" @click="remove(user)">删除</button>
        </li>
      </ul>
    </section>
    <section class="admin-card" aria-labelledby="create-title">
      <h2 id="create-title">新建账号</h2>
      <form @submit.prevent="create">
        <label class="admin-field">用户名 <input v-model="username" type="text" autocomplete="off" :disabled="busy" required /></label>
        <label class="admin-field">密码 <input v-model="password" type="password" autocomplete="new-password" :disabled="busy" required /></label>
        <label class="admin-field">角色
          <select v-model="role" :disabled="busy"><option value="reader">读者</option><option value="admin">管理员</option></select>
        </label>
        <p v-if="createError" class="admin-error" role="alert">{{ createError }}</p>
        <button type="submit" class="admin-button primary" :disabled="busy">创建账号</button>
      </form>
    </section>
  </AdminPage>
</template>

<style scoped>
ul { padding: 0; margin: 0; list-style: none; }
li { display: flex; align-items: center; gap: 8px; padding-block: 8px; border-bottom: 1px solid var(--gh-border-muted); }
li:last-child { border: 0; }
.user-name { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.user-role { flex: none; padding: 4px 8px; border-radius: 6px; background: var(--gh-canvas); color: var(--gh-fg-muted); font-size: 13px; }
</style>
