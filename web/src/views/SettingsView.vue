<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { api } from '../api/client'
import AdminPage from '../components/AdminPage.vue'
import { isAndroid } from '../platform'

const fields = [
  { key: 'deepseek_api_key', label: 'DeepSeek API Key' },
  { key: 'volc_access_key', label: '火山引擎 Access Key' },
  { key: 'volc_secret_key', label: '火山引擎 Secret Key' },
] as const
const draft = reactive({ deepseek_api_key: '', volc_access_key: '', volc_secret_key: '' })
const masked = ref<Record<string, string>>({})
const loaded = ref(false)
const fetching = ref(false)
const busy = ref(false)
const error = ref('')
const status = ref('')
const hasChanges = computed(() => fields.some(({ key }) => draft[key].trim()))
const hasKeys = computed(() => fields.some(({ key }) => Boolean(masked.value[key])))

async function load() {
  if (fetching.value) return
  fetching.value = true
  error.value = ''
  try {
    masked.value = await api.getSettings()
    loaded.value = true
  } catch {
    loaded.value = false
    error.value = '无法读取 API 密钥的配置状态。'
  } finally {
    fetching.value = false
  }
}

async function save(clear?: 'all' | 'deepseek' | 'volc') {
  if (busy.value || !loaded.value) return
  if (clear) {
    const service = clear === 'deepseek' ? 'DeepSeek' : clear === 'volc' ? '火山引擎' : '全部 API'
    if (!window.confirm(`清除${service}密钥？`)) return
  }
  const patch: Record<string, string> = {}
  for (const { key } of fields) {
    const value = draft[key].trim()
    if (!clear && value) patch[key] = value
    if (clear === 'all' || (clear === 'deepseek' && key === 'deepseek_api_key') ||
      (clear === 'volc' && key.startsWith('volc_'))) patch[key] = ''
  }
  if (!Object.keys(patch).length) return
  busy.value = true
  error.value = ''
  status.value = ''
  try {
    await api.putSettings(patch)
    for (const { key } of fields) if (key in patch) draft[key] = ''
    status.value = clear === 'all' ? '已清除全部密钥。' : clear ? '已清除此服务的密钥。' : '设置已保存。'
    await load()
  } catch {
    error.value = '设置保存失败，请重试。'
  } finally {
    busy.value = false
  }
}

onMounted(load)
</script>

<template>
  <AdminPage title="设置">
    <section class="admin-card" aria-labelledby="keys-title">
      <h2 id="keys-title">API 密钥</h2>
      <p v-if="error" class="admin-error" role="alert">
        {{ error }}
        <button v-if="!loaded" type="button" class="admin-button" @click="load">重试</button>
      </p>
      <p v-if="status" role="status">{{ status }}</p>
      <p v-if="!loaded && !error" role="status">正在读取配置…</p>
      <form v-if="loaded" @submit.prevent="save()">
        <div v-for="{ key, label } in fields" :key="key" class="admin-field">
          <label :for="key">{{ label }}</label>
          <input v-if="masked[key]" :aria-label="`${label} 当前值`" :value="masked[key]" type="text" disabled />
          <input
            :id="key"
            v-model="draft[key]"
            type="password"
            autocomplete="new-password"
            :placeholder="masked[key] ? '输入新密钥以覆盖' : '输入密钥'"
            :disabled="busy"
          />
        </div>
        <div class="admin-actions">
          <button type="submit" class="admin-button primary" :disabled="busy || !hasChanges">保存</button>
          <template v-if="isAndroid">
            <button type="button" class="admin-button danger" :disabled="busy || !masked.deepseek_api_key" @click="save('deepseek')">清除 DeepSeek</button>
            <button type="button" class="admin-button danger" :disabled="busy || !(masked.volc_access_key || masked.volc_secret_key)" @click="save('volc')">清除火山引擎</button>
          </template>
          <button v-else type="button" class="admin-button danger" :disabled="busy || !hasKeys" @click="save('all')">清除全部</button>
        </div>
      </form>
    </section>
  </AdminPage>
</template>
