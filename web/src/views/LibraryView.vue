<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { api } from '../api/client'
import type { BookMeta } from '../api/types'
import ProgressBar from '../components/ProgressBar.vue'
import SideNav from '../components/SideNav.vue'
import LocalCover from '../components/LocalCover.vue'
import { useAuthStore } from '../stores/auth'
import { useLibraryStore } from '../stores/library'
import { isAndroid } from '../platform'

const auth = isAndroid ? null : useAuthStore()
const library = useLibraryStore()

const canManageBooks = computed(() => isAndroid || auth?.user?.role === 'admin')
const fileInput = ref<HTMLInputElement | null>(null)
const failedCovers = ref<Set<number>>(new Set())
const importing = ref(false)
const deletingId = ref<number | null>(null)
const navOpen = ref(false)

onMounted(() => {
  void library.load()
})

// A successful load replaces the books array; retry cover images that may have
// failed transiently (e.g. a request racing an import/reload).
watch(
  () => library.books,
  () => {
    failedCovers.value = new Set()
  },
)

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

function authorLabel(book: BookMeta): string {
  return book.author || '佚名'
}

function progressLabel(percent: number): string {
  const pct = Math.round(percent)
  if (pct <= 0) return '还没开始'
  if (pct >= 100) return '已读 100%'
  return `已读 ${pct}%`
}

function chooseFile() {
  if (importing.value) return
  fileInput.value?.click()
}

async function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file || importing.value) {
    input.value = ''
    return
  }
  importing.value = true
  try {
    await library.importBook(file)
  } finally {
    importing.value = false
    input.value = ''
  }
}

async function confirmDelete(book: BookMeta) {
  if (deletingId.value !== null) return
  const confirmed = window.confirm(
    `删除《${book.title}》？\n这会移除导入的 epub 和${isAndroid ? '本机' : '所有读者的'}阅读进度，且无法恢复。`,
  )
  if (!confirmed) return
  deletingId.value = book.id
  try {
    await library.remove(book.id)
  } finally {
    deletingId.value = null
  }
}
</script>

<template>
  <div class="library-page">
    <header class="library-header">
      <button type="button" class="menu-button" aria-label="打开导航" :aria-expanded="navOpen" @click="navOpen = true">☰</button>
      <h1 class="page-title">书架</h1>
      <template v-if="canManageBooks">
        <input
          ref="fileInput"
          class="file-input"
          type="file"
          accept=".epub,application/epub+zip"
          @change="onFileChange"
        />
        <button type="button" class="import-button" :disabled="importing" @click="chooseFile">
          {{ importing ? '导入中…' : '＋ 导入 epub' }}
        </button>
      </template>
    </header>
    <SideNav v-if="navOpen" :admin="canManageBooks" @close="navOpen = false" @navigate="navOpen = false" />

    <p v-if="library.error" class="library-error" role="alert">{{ library.error }}</p>
    <p v-else-if="library.loading" class="library-status">加载中…</p>
    <p v-else-if="library.books.length === 0" class="library-status">书库还是空的。</p>

    <div class="book-grid">
      <article v-for="book in library.books" :key="book.id" class="book-card">
        <RouterLink
          class="book-link"
          :to="{ name: 'reader', params: { id: book.id } }"
          :aria-label="book.title.trim() ? undefined : '打开书籍'"
        >
          <div class="book-cover">
            <LocalCover v-if="isAndroid && showCover(book)" class="cover-img" :path="api.coverUrl(book.id)" @error="coverFailed(book.id)" />
            <img
              v-else-if="showCover(book)"
              class="cover-img"
              :src="api.coverUrl(book.id)"
              alt=""
              @error="coverFailed(book.id)"
            />
            <div v-else class="cover-placeholder" aria-hidden="true">{{ initial(book.title) }}</div>
          </div>
          <h2 class="book-title" :title="book.title">{{ book.title }}</h2>
        </RouterLink>
        <button
          v-if="canManageBooks"
          type="button"
          class="delete-button"
          :disabled="deletingId === book.id"
          @click.stop="confirmDelete(book)"
        >
          {{ deletingId === book.id ? '删除中…' : '删除' }}
        </button>
        <p class="book-author" :title="authorLabel(book)">{{ authorLabel(book) }}</p>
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
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 44px;
  min-height: 44px;
  padding: 0;
  font-family: var(--font-ui);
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
  min-width: 44px;
  min-height: 44px;
  padding: 8px 14px;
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
  --card-padding: 10px;
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: var(--card-padding);
  background: var(--gh-bg);
  border: 1px solid var(--gh-border);
  border-radius: 6px;
}

.book-link {
  display: block;
  color: inherit;
  text-decoration: none;
}

.book-cover {
  position: relative;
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

.delete-button {
  position: absolute;
  top: calc(var(--card-padding) + 6px);
  right: calc(var(--card-padding) + 6px);
  min-width: 44px;
  min-height: 44px;
  padding: 0 10px;
  font-family: var(--font-ui);
  font-size: 12px;
  font-weight: 600;
  color: var(--gh-danger);
  background: var(--gh-bg);
  border: 1px solid var(--gh-border);
  border-radius: 6px;
  cursor: pointer;
}

.delete-button:disabled {
  opacity: 0.6;
  cursor: default;
}

.book-title {
  margin: 8px 0 2px;
  min-height: 1.4em;
  font-size: 14px;
  font-weight: 600;
  line-height: 1.4;
  color: var(--gh-fg);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.book-link:hover .book-title { text-decoration: underline; }

.book-author {
  margin: 0 0 8px;
  min-height: 1.4em;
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
