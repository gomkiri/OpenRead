<script setup lang="ts">
defineProps<{ title: string; drawerOpen: boolean; panel: 'prefs' | 'levels' | null; ready: boolean }>()
const emit = defineEmits<{ menu: []; prefs: []; levels: [] }>()
</script>

<template>
  <header class="reader-topbar">
    <button type="button" aria-label="章节目录" :aria-expanded="drawerOpen" @click="emit('menu')">☰</button>
    <h1 :title="title">{{ title }}</h1>
    <button type="button" aria-label="阅读设置" :aria-expanded="panel === 'prefs'" :disabled="!ready" @click="emit('prefs')">Aa</button>
    <button type="button" aria-label="词汇等级" :aria-expanded="panel === 'levels'" :disabled="!ready" @click="emit('levels')">词汇</button>
  </header>
</template>

<style scoped>
.reader-topbar {
  display: flex;
  flex: none;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  background: var(--gh-bg);
  border-bottom: 1px solid var(--gh-border);
}

h1 {
  flex: 1;
  min-width: 0;
  margin: 0;
  overflow: hidden;
  font-size: 16px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

button {
  min-width: 44px;
  min-height: 44px;
  padding: 0 8px;
  border: 1px solid var(--gh-border);
  border-radius: 6px;
  color: inherit;
  background: var(--gh-bg);
  font: inherit;
  cursor: pointer;
}

button:disabled {
  color: var(--gh-fg-muted);
  cursor: default;
}
</style>
