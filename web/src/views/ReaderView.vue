<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute } from 'vue-router'
import { api } from '../api/client'
import type { ChapterContent, ChapterMeta, Preferences, Progress } from '../api/types'
import BottomSheet from '../components/BottomSheet.vue'
import ChapterList from '../components/ChapterList.vue'
import LevelPanel from '../components/LevelPanel.vue'
import PrefsPanel from '../components/PrefsPanel.vue'
import TopBar from '../components/TopBar.vue'
import TranslateSheet from '../components/TranslateSheet.vue'
import WordSheet from '../components/WordSheet.vue'
import { applyUnderlines } from '../lib/annotate'
import { includedLevels } from '../lib/levels'
import { localImage } from '../lib/localImage'
import { useReaderLookup } from '../lib/readerLookup'
import { usePrefsStore } from '../stores/prefs'
import { isAndroid } from '../platform'

const route = useRoute()
const bookId = computed(() => Number(route.params.id))
const chapters = ref<ChapterMeta[]>([])
const chapter = ref<(ChapterContent & { index: number }) | null>(null)
const nextChapter = computed(() => {
  const position = chapters.value.findIndex(({ index }) => index === chapter.value?.index)
  return position < 0 ? undefined : chapters.value[position + 1]
})
const scrollEl = ref<HTMLElement | null>(null)
const bodyEl = ref<HTMLElement | null>(null)
const drawerOpen = ref(false)
const loading = ref(false)
const loadError = ref('')
const saveError = ref('')
const prefs = usePrefsStore()
const panel = ref<'prefs' | 'levels' | null>(null)
const preview = ref<Partial<Preferences>>({})
const displayedPrefs = computed(() => ({ ...prefs.prefs, ...preview.value }))
const included = computed(() => includedLevels(prefs.prefs.level))
const readerStyle = computed(() => ({
  '--reader-font-size': `${displayedPrefs.value.font_size}px`,
  '--reader-line-height': displayedPrefs.value.line_height,
  '--reader-para-gap': `${displayedPrefs.value.para_gap}em`,
  '--reader-page-width': `${displayedPrefs.value.page_width}em`,
}))
const lookup = useReaderLookup(isAndroid)
const {
  result, loading: lookingUp, error: lookupError, wordTranslation, wordTranslationError,
  explanation, explaining, explainError, pressing,
} = lookup

const sentenceCounts = new Map<number, number>()
let words: HTMLElement[] = []
let activeBookId = 0
let requestId = 0
let failedChapter: { index: number; fragment: string } | null = null
let lastScrollTop = 0
let saveTimer: number | undefined
let saves = Promise.resolve()
let lastPosition: Progress | null = null
let imageRequests: AbortController | undefined
const imageURLs: string[] = []

function clearImages() {
  imageRequests?.abort()
  for (const url of imageURLs.splice(0)) URL.revokeObjectURL(url)
}

async function loadImages(body: HTMLElement) {
  const pending = imageRequests = new AbortController()
  for (const image of body.querySelectorAll<HTMLElement>('img[data-openread-image], image[data-openread-image]')) {
    try {
      const url = await localImage(image.dataset.openreadImage!, pending.signal)
      if (pending.signal.aborted) {
        URL.revokeObjectURL(url)
        return
      }
      imageURLs.push(url)
      image.setAttribute(image.namespaceURI === 'http://www.w3.org/2000/svg' ? 'href' : 'src', url)
      if (image instanceof HTMLImageElement) await image.decode()
    } catch {
      if (pending.signal.aborted) return
    }
  }
}

function cancelScheduledSave() {
  window.clearTimeout(saveTimer)
  saveTimer = undefined
}

function bookPercent(chapterIndex: number, sentencesRead: number): number {
  const knownCounts = [...sentenceCounts.values()].filter((count) => count > 0)
  const average = knownCounts.length
    ? knownCounts.reduce((sum, count) => sum + count, 0) / knownCounts.length
    : 1
  const counts = chapters.value.map(({ index }) => sentenceCounts.get(index) ?? average)
  const position = chapters.value.findIndex(({ index }) => index === chapterIndex)
  const total = counts.reduce((sum, count) => sum + count, 0)
  const before = counts.slice(0, position).reduce((sum, count) => sum + count, 0)
  return total > 0 ? Math.min(100, ((before + sentencesRead) / total) * 100) : 0
}

function saveProgress(index: number, sentence: number, sentencesRead = sentence) {
  const id = activeBookId
  let percent = bookPercent(index, sentencesRead)
  // Learning a chapter's real length can lower the estimate as the reader moves forward.
  if (lastPosition && (
    index > lastPosition.chapter_idx
    || (index === lastPosition.chapter_idx && sentence >= lastPosition.sentence_idx)
  )) {
    percent = Math.max(lastPosition.percent, percent)
  }
  const progress: Progress = {
    chapter_idx: index,
    sentence_idx: sentence,
    percent,
  }
  lastPosition = progress
  // A slow write must finish before a newer position is sent.
  saves = saves.then(async () => {
    try {
      await api.putProgress(id, progress)
      if (activeBookId === id) saveError.value = ''
    } catch {
      if (activeBookId === id) saveError.value = '阅读进度保存失败。'
    }
  })
}

function saveVisiblePosition() {
  cancelScheduledSave()
  const scroll = scrollEl.value
  const current = chapter.value
  const body = bodyEl.value
  if (!scroll || !current || !body) return

  const viewport = scroll.getBoundingClientRect()
  let anchor: HTMLElement | undefined
  for (const word of words) {
    const bounds = word.getBoundingClientRect()
    if (bounds.top >= viewport.bottom) break
    anchor = word
    if (bounds.bottom > viewport.top) break
  }
  const count = sentenceCounts.get(current.index) ?? 0
  const atEnd = viewport.height > 0 && body.getBoundingClientRect().bottom <= viewport.bottom + 1
  const sentence = Number(anchor?.dataset.s ?? 0)
  saveProgress(current.index, sentence, atEnd ? count : sentence)
}

function scheduleSave() {
  const scroll = scrollEl.value
  if (!scroll || !chapter.value || scroll.scrollTop === lastScrollTop) return
  lastScrollTop = scroll.scrollTop
  cancelScheduledSave()
  saveTimer = window.setTimeout(saveVisiblePosition, 800)
}

function scrollToFragment(fragment: string) {
  if (!fragment || !bodyEl.value) return
  const targets = bodyEl.value.querySelectorAll('[id], a[name]')
  for (const target of targets) {
    if (target.id === fragment || target.getAttribute('name') === fragment) {
      target.scrollIntoView({ block: 'start' })
      return
    }
  }
}

async function loadChapter(index: number, restoreSentence = 0, saveOnLoad = false, fragment = '') {
  const request = ++requestId
  loading.value = true
  loadError.value = ''
  failedChapter = null
  try {
    const content = await api.chapter(activeBookId, index)
    if (request !== requestId) return

    cancelScheduledSave()
    lookup.close()
    closePanel()
    if (isAndroid) clearImages()
    chapter.value = { ...content, index }
    await nextTick()
    if (request !== requestId || !bodyEl.value || !scrollEl.value) return
    if (isAndroid) await loadImages(bodyEl.value)
    if (request !== requestId || !bodyEl.value || !scrollEl.value) return

    applyUnderlines(bodyEl.value, included.value)
    words = [...bodyEl.value.querySelectorAll<HTMLElement>('span[data-s]')]
    const lastWord = words.at(-1)
    sentenceCounts.set(index, lastWord ? Number(lastWord.dataset.s) + 1 : 0)
    scrollEl.value.scrollTop = 0
    if (restoreSentence > 0) {
      words.find((word) => Number(word.dataset.s) === restoreSentence)
        ?.scrollIntoView({ block: 'start' })
    }
    scrollToFragment(fragment)
    lastScrollTop = scrollEl.value.scrollTop
    if (saveOnLoad) {
      if (fragment) saveVisiblePosition()
      else saveProgress(index, 0)
    }
  } catch {
    if (request !== requestId) return
    failedChapter = saveOnLoad ? { index, fragment } : null
    loadError.value = '章节加载失败。'
  } finally {
    if (request === requestId) loading.value = false
  }
}

async function openBook(id: number) {
  if (saveTimer !== undefined) saveVisiblePosition()
  const request = ++requestId
  activeBookId = id
  chapters.value = []
  if (isAndroid) clearImages()
  chapter.value = null
  sentenceCounts.clear()
  words = []
  lastPosition = null
  drawerOpen.value = false
  lookup.close()
  closePanel()
  failedChapter = null
  saveError.value = ''
  loadError.value = ''
  loading.value = true
  try {
    if (!Number.isSafeInteger(id) || id < 1) {
      loadError.value = '书籍编号无效。'
      return
    }
    const [toc, progress] = await Promise.all([api.toc(id), api.getProgress(id), prefs.load()])
    if (request !== requestId) return
    chapters.value = toc
    const first = toc[0]
    if (!first) {
      loadError.value = '这本书没有可阅读的章节。'
      return
    }
    const saved = toc.find(({ index }) => index === progress.chapter_idx)
    if (saved) lastPosition = progress
    await loadChapter(saved?.index ?? first.index, saved ? progress.sentence_idx : 0)
  } catch {
    if (request === requestId) loadError.value = '书籍或阅读进度加载失败。'
  } finally {
    if (request === requestId) loading.value = false
  }
}

function selectChapter(index: number, fragment?: string) {
  drawerOpen.value = false
  if (index === chapter.value?.index) {
    requestId++
    loading.value = false
    failedChapter = null
    loadError.value = ''
    if (fragment !== undefined && scrollEl.value) {
      lookup.close()
      if (fragment) scrollToFragment(fragment)
      else scrollEl.value.scrollTop = 0
      lastScrollTop = scrollEl.value.scrollTop
      saveVisiblePosition()
    }
  } else {
    void loadChapter(index, 0, true, fragment)
  }
}

function openNextChapter() {
  const next = nextChapter.value
  if (!next || loading.value) return
  selectChapter(next.index)
}

function clickChapterBody(event: MouseEvent) {
  const link = event.target instanceof Element ? event.target.closest('a[href]') : null
  const href = link?.getAttribute('href')?.trim()
  if (!link || !href?.startsWith('#') || !chapter.value) {
    lookup.click(event)
    return
  }

  event.preventDefault()
  const destination = link.getAttribute('data-reader-chapter')
  const index = destination === null ? chapter.value.index : Number(destination)
  if (!chapters.value.some((entry) => entry.index === index)) return

  let fragment = href.slice(1)
  try {
    fragment = decodeURIComponent(fragment)
  } catch {
    // EPUBs can contain a literal percent sign in an anchor.
  }
  selectChapter(index, fragment)
}

function retryLoad() {
  if (failedChapter === null) void openBook(bookId.value)
  else void loadChapter(failedChapter.index, 0, true, failedChapter.fragment)
}

function closePanel() {
  panel.value = null
  preview.value = {}
}

function togglePanel(next: 'prefs' | 'levels') {
  const previous = panel.value
  closePanel()
  if (previous !== next) panel.value = next
}

function openDrawer() {
  closePanel()
  drawerOpen.value = true
}

function updatePrefs(patch: Partial<Preferences>) {
  preview.value = {}
  void prefs.update(patch)
}

function selectLevel(level: Preferences['level']) {
  closePanel()
  if (level !== prefs.prefs.level) updatePrefs({ level })
}

watch(bookId, openBook, { immediate: true })
watch(included, (levels) => {
  if (bodyEl.value) applyUnderlines(bodyEl.value, levels)
})

onBeforeRouteLeave((to) => {
  if (saveTimer !== undefined) saveVisiblePosition()
  // The bookshelf fetches the stored percentage as soon as it mounts.
  if (to.name === 'library') return saves
})

function closeOnBack(event: Event) {
  if (result.value) lookup.close()
  else if (drawerOpen.value) drawerOpen.value = false
  else if (panel.value) closePanel()
  else return
  event.preventDefault()
}

function saveWhenHidden(event: Event) {
  if ((event.type === 'openread-background' || document.visibilityState === 'hidden') && saveTimer !== undefined) {
    saveVisiblePosition()
  }
}

onMounted(() => {
  if (!isAndroid) return
  window.addEventListener('openread-back', closeOnBack)
  document.addEventListener('visibilitychange', saveWhenHidden)
  document.addEventListener('openread-background', saveWhenHidden)
})

onBeforeUnmount(() => {
  if (isAndroid) {
    clearImages()
    window.removeEventListener('openread-back', closeOnBack)
    document.removeEventListener('visibilitychange', saveWhenHidden)
    document.removeEventListener('openread-background', saveWhenHidden)
  }
  if (saveTimer !== undefined) saveVisiblePosition()
  lookup.close()
  requestId++
})
</script>

<template>
  <div
    class="reader-page"
    :class="`theme-${prefs.prefs.theme}`"
    :style="readerStyle"
    @keydown.esc="closePanel"
  >
    <TopBar
      :title="chapter?.title ?? '阅读器'"
      :drawer-open="drawerOpen"
      :ready="prefs.loaded && !!chapter"
      :panel="panel"
      @menu="openDrawer"
      @prefs="togglePanel('prefs')"
      @levels="togglePanel('levels')"
    />
    <div v-if="panel" class="panel-backdrop" aria-hidden="true" @click="closePanel" />
    <PrefsPanel
      v-if="panel === 'prefs'"
      :prefs="displayedPrefs"
      @preview="preview = $event"
      @update="updatePrefs"
    />
    <LevelPanel v-if="panel === 'levels'" :current="prefs.prefs.level" @select="selectLevel" />
    <ChapterList
      v-if="drawerOpen"
      :chapters="chapters"
      :current="chapter?.index ?? null"
      @close="drawerOpen = false"
      @select="selectChapter"
    />

    <p v-if="loading" class="reader-status" role="status">正在加载…</p>
    <p v-if="loadError" class="reader-status" role="alert">
      {{ loadError }} <button type="button" @click="retryLoad">重试</button>
    </p>
    <p v-if="saveError" class="reader-status" role="status">
      {{ saveError }} <button type="button" @click="saveVisiblePosition">重试</button>
    </p>
    <p v-if="prefs.error" class="reader-status" role="status">
      {{ prefs.error }} <button v-if="prefs.loadFailed" type="button" @click="prefs.load()">重试</button>
    </p>

    <main ref="scrollEl" class="reader-scroll" tabindex="0" aria-label="章节正文" @scroll.passive="scheduleSave">
      <div
        v-if="chapter"
        ref="bodyEl"
        class="reader-body"
        :class="{ 'is-pressing': pressing }"
        data-chapter
        @click="clickChapterBody"
        @dblclick="lookup.doubleClick"
        @pointerdown="lookup.pointerDown"
        @pointermove="lookup.pointerMove"
        @pointerup="lookup.pointerEnd"
        @pointercancel="lookup.pointerEnd"
        @contextmenu="lookup.contextMenu"
        v-html="chapter.html"
      />
      <footer v-if="chapter" class="reader-chapter-end">
        <button v-if="nextChapter" type="button" :disabled="loading" @click="openNextChapter">
          进入下一章
        </button>
        <p v-else>已读完本书</p>
      </footer>
    </main>
    <BottomSheet :open="result !== null" :expanded="explaining || !!explanation" @close="lookup.close">
      <WordSheet
        v-if="result?.kind === 'word'"
        :key="result.word"
        :word="result.word"
        :info="result.info"
        :loading="lookingUp"
        :error="lookupError"
        :machine-translation="wordTranslation"
        :machine-error="wordTranslationError"
        :explicit-online="isAndroid"
        @translate="lookup.translateSelected"
        @translate-word="lookup.translateCurrent"
      />
      <TranslateSheet
        v-else-if="result?.kind === 'sentence'"
        :sentence="result.sentence"
        :translation="result.translation"
        :explanation="explanation"
        :loading="lookingUp"
        :error="lookupError"
        :explaining="explaining"
        :explain-error="explainError"
        :explicit-online="isAndroid"
        @explain="lookup.explain"
        @translate="lookup.translateCurrent"
      />
    </BottomSheet>
  </div>
</template>

<style scoped>
.reader-page {
  position: relative;
  display: flex;
  flex-direction: column;
  height: 100dvh;
  color: var(--gh-fg);
  background: var(--reader-canvas, var(--gh-bg));
}

.reader-topbar { position: relative; z-index: 2; }
.panel-backdrop { position: absolute; inset: 0; z-index: 1; }
.reader-panel {
  position: absolute;
  inset: 62px 12px auto auto;
  z-index: 2;
  width: min(320px, calc(100% - 24px));
  max-height: calc(100% - 74px);
  overflow: auto;
  padding: 12px;
  border: 1px solid var(--gh-border);
  border-radius: 8px;
  background: var(--gh-bg);
}

.reader-status {
  margin: 0;
  padding: 8px 16px;
  color: var(--gh-fg-muted);
  background: var(--gh-canvas);
  text-align: center;
}

.reader-scroll {
  flex: 1;
  min-height: 0;
  overflow: auto;
  touch-action: pan-y pinch-zoom;
}

.reader-body,
.reader-chapter-end {
  max-width: min(var(--reader-page-width, 42em), 720px);
  margin-inline: auto;
  padding: 16px;
  font-size: var(--reader-font-size, 17px);
  background: var(--reader-paper, var(--gh-bg));
}

.reader-body {
  font-family: var(--font-reading);
  line-height: var(--reader-line-height, 1.85);
  overflow-wrap: anywhere;
}

.reader-chapter-end { text-align: center; }
.reader-chapter-end p { margin: 0; color: var(--gh-fg-muted); }
.reader-chapter-end button {
  min-height: 44px;
  padding: 8px 18px;
  border: 1px solid var(--gh-border);
  border-radius: 8px;
  background: var(--gh-canvas);
  color: var(--gh-accent);
  font: inherit;
  cursor: pointer;
}
.reader-chapter-end button:hover:enabled { border-color: var(--gh-accent); }
.reader-chapter-end button:focus-visible { outline: 2px solid var(--gh-accent); outline-offset: 2px; }
.reader-chapter-end button:disabled { color: var(--gh-fg-muted); cursor: default; }

.reader-body :deep(p) { margin: 0 0 var(--reader-para-gap, 1em); }
.reader-body :deep(img) { max-width: 100%; height: auto; }
.reader-body :deep(a) { color: var(--gh-accent); }
.reader-body :deep(.reader-word-selected) { background: var(--gh-sel); color: var(--gh-selection-fg, var(--gh-fg)); }
.reader-body.is-pressing { user-select: none; -webkit-user-select: none; -webkit-touch-callout: none; }
</style>
