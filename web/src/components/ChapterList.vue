<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import type { ChapterMeta } from '../api/types'

defineProps<{ chapters: ChapterMeta[]; current: number | null }>()
const emit = defineEmits<{ select: [index: number]; close: [] }>()
const drawer = ref<HTMLDialogElement | null>(null)

onMounted(() => drawer.value?.showModal())
onBeforeUnmount(() => drawer.value?.close())
</script>

<template>
  <dialog
    ref="drawer"
    class="chapter-drawer"
    aria-labelledby="chapter-list-title"
    @cancel.prevent="emit('close')"
    @click.self="emit('close')"
  >
    <div class="chapter-drawer-content">
      <header>
        <RouterLink :to="{ name: 'library' }">← 书架</RouterLink>
        <button type="button" class="close-button" aria-label="关闭目录" @click="emit('close')">×</button>
      </header>
      <nav aria-labelledby="chapter-list-title">
        <h2 id="chapter-list-title">章节目录</h2>
        <ol>
          <li v-for="chapter in chapters" :key="chapter.index">
            <button
              type="button"
              :aria-current="chapter.index === current ? 'location' : undefined"
              @click="emit('select', chapter.index)"
            >
              {{ chapter.title }}
            </button>
          </li>
        </ol>
      </nav>
    </div>
  </dialog>
</template>

<style scoped>
.chapter-drawer {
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

.chapter-drawer::backdrop { background: rgb(31 35 40 / 40%); }
.chapter-drawer-content { min-height: 100%; padding: 12px; }
header { display: flex; align-items: center; justify-content: space-between; }
header a { padding: 12px 8px; color: var(--gh-accent); }
h2 { margin: 12px 8px; font-size: 16px; }
ol { margin: 0; padding: 0; list-style: none; }

button {
  min-height: 44px;
  padding: 6px 8px;
  border: 0;
  border-radius: 6px;
  color: inherit;
  background: transparent;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

li button { width: 100%; overflow-wrap: anywhere; }
button:hover { background: var(--gh-canvas); }
button[aria-current] { color: var(--gh-accent); background: var(--gh-accent-muted); }
.close-button { min-width: 44px; text-align: center; }
</style>
