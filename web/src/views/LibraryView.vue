<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/client'
import type { BookMeta } from '../api/types'
import ProgressBar from '../components/ProgressBar.vue'
import { useAuthStore } from '../stores/auth'
import { useLibraryStore } from '../stores/library'

const auth = useAuthStore()
const library = useLibraryStore()

const isAdmin = computed(() => auth.user?.role === 'admin')
const fileInput = ref<HTMLInputElement | null>(null)
const failedCovers = ref<Set<number>>(new Set())

onMounted(() => {
  void library.load()
})

function showCover(book: BookMeta): boolean {
  return book.has_cover && !failedCovers.value.has(book.id)
}

function coverFailed(id: number) {
  const next = new Set(failedCovers.value)
  next.add(id)
  failedCovers.value = next
}

function initial(title: string): string {
  return title.trim().charAt(0).toUpperCase() || '?'
}

function progressLabel(percent: number): string {
  if (percent <= 0) return '还没开始'
  if (percent >= 100) return '已读 100%'
  return `已读 ${Math.round(percent)}%`
}

function chooseFile() {
  fileInput.value?.click()
}

async function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  await library.importBook(file)
  input.value = ''
}
</script>

<template>
  <div class="library-page">
    <header class="library-header">
      <button type="button" class="menu-button" aria-label="打开导航">☰</button>
      <h1 class="page-title">书架</h1>
      <template v-if="isAdmin">
        <input
          ref="fileInput"
          class="file-input"
          type="file"
          accept=".epub,application/epub+zip"
          @change="onFileChange"
        />
        <button type="button" class="import-button" @click="chooseFile">＋ 导入 epub</button>
      </template>
    </header>

    <p v-if="library.error" class="library-error" role="alert">{{ library.error }}</p>
    <p v-else-if="library.loading" class="library-status">加载中…</p>
    <p v-else-if="library.books.length === 0" class="library-status">书库还是空的。</p>

    <div class="book-grid">
      <article v-for="book in library.books" :key="book.id" class="book-card">
        <div class="book-cover">
          <img
            v-if="showCover(book)"
            class="cover-img"
            :src="api.coverUrl(book.id)"
            :alt="book.title"
            @error="coverFailed(book.id)"
          />
          <div v-else class="cover-placeholder" aria-hidden="true">{{ initial(book.title) }}</div>
        </div>
        <h2 class="book-title" :title="book.title">{{ book.title }}</h2>
        <p class="book-author" :title="book.author">{{ book.author }}</p>
        <ProgressBar :percent="book.percent" />
        <p class="progress-label">{{ progressLabel(book.percent) }}</p>
      </article>
    </div>
  </div>
</template>

<style scoped>
.library-page {
  min-height: 100vh;
  background: var(--gh-canvas);
  font-family: var(--font-ui);
}

.library-header {
  position: sticky;
  top: 0;
  z-index: 1;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px;
  background: var(--gh-bg);
  border-bottom: 1px solid var(--gh-border-muted);
}

.menu-button {
  width: 32px;
  height: 32px;
  padding: 0;
  font-size: 16px;
  line-height: 1;
  color: var(--gh-fg);
  background: transparent;
  border: 1px solid transparent;
  border-radius: 6px;
  cursor: pointer;
}

.menu-button:hover {
  background: var(--gh-canvas);
}

.page-title {
  flex: 1;
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--gh-fg);
}

.file-input {
  display: none;
}

.import-button {
  min-height: 32px;
  padding: 4px 12px;
  font-family: var(--font-ui);
  font-size: 13px;
  font-weight: 600;
  color: var(--gh-bg);
  background: var(--gh-accent);
  border: 1px solid transparent;
  border-radius: 6px;
  cursor: pointer;
}

.import-button:disabled {
  opacity: 0.6;
  cursor: default;
}

.library-error {
  margin: 12px;
  padding: 8px 12px;
  font-size: 14px;
  color: var(--gh-danger);
  background: var(--gh-bg);
  border: 1px solid var(--gh-danger);
  border-radius: 6px;
}

.library-status {
  margin: 24px 12px;
  font-size: 14px;
  text-align: center;
  color: var(--gh-fg-muted);
}

.book-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  max-width: 720px;
  margin: 0 auto;
  padding: 12px;
}

.book-card {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: 10px;
  background: var(--gh-bg);
  border: 1px solid var(--gh-border);
  border-radius: 6px;
}

.book-cover {
  width: 100%;
  aspect-ratio: 3 / 4;
  overflow: hidden;
  background: var(--gh-canvas);
  border-radius: 6px;
}

.cover-img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.cover-placeholder {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  font-size: 32px;
  font-weight: 600;
  color: var(--gh-fg-subtle);
  background: var(--gh-canvas);
}

.book-title {
  margin: 8px 0 2px;
  font-size: 14px;
  font-weight: 600;
  line-height: 1.4;
  color: var(--gh-fg);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.book-author {
  margin: 0 0 8px;
  font-size: 12px;
  line-height: 1.4;
  color: var(--gh-fg-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.progress-label {
  margin: 4px 0 0;
  font-size: 11px;
  line-height: 1.4;
  color: var(--gh-fg-muted);
  white-space: nowrap;
}
</style>
