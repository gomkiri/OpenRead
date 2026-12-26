<script setup lang="ts">
import { ref } from 'vue'
import SideNav from './SideNav.vue'

defineProps<{ title: string }>()
const navOpen = ref(false)
</script>

<template>
  <header class="admin-header">
    <button type="button" class="admin-button" aria-label="打开导航" :aria-expanded="navOpen" @click="navOpen = true">☰</button>
    <h1>{{ title }}</h1>
  </header>
  <SideNav v-if="navOpen" admin @close="navOpen = false" @navigate="navOpen = false" />
  <main class="admin-content"><slot /></main>
</template>

<style scoped>
.admin-header {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 8px 12px;
  background: var(--gh-bg);
  border-bottom: 1px solid var(--gh-border);
}
h1 { margin: 0; font-size: 18px; }
.admin-content { width: min(100%, 720px); margin: 0 auto; padding: 16px; }
</style>

<style>
.admin-card {
  padding: 16px;
  margin-bottom: 16px;
  background: var(--gh-bg);
  border: 1px solid var(--gh-border);
  border-radius: 6px;
}
.admin-card h2 { margin: 0 0 12px; font-size: 16px; }
.admin-field { display: grid; gap: 4px; margin: 0 0 16px; }
.admin-field input, .admin-field select, .admin-button {
  min-height: 44px;
  padding: 6px 12px;
  border: 1px solid var(--gh-border);
  border-radius: 6px;
  color: var(--gh-fg);
  background: var(--gh-bg);
  font: inherit;
}
.admin-field input:disabled { color: var(--gh-fg-muted); background: var(--gh-canvas); }
.admin-button { min-width: 44px; cursor: pointer; }
.admin-button:disabled { opacity: .65; cursor: default; }
.admin-button.primary { color: var(--gh-bg); background: var(--gh-accent); border-color: var(--gh-accent); }
.admin-button.danger, .admin-error { color: var(--gh-danger); }
.admin-actions { display: flex; gap: 8px; flex-wrap: wrap; }
</style>
