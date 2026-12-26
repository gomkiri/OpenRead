<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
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
import { useReaderLookup } from '../lib/readerLookup'
import { usePrefsStore } from '../stores/prefs'

const route = useRoute()
const bookId = computed(() => Number(route.params.id))
const chapters = ref<ChapterMeta[]>([])
const chapter = ref<(ChapterContent & { index: number }) | null>(null)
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
const lookup = useReaderLookup()
const {
  result, loading: lookingUp, error: lookupError, wordTranslation, wordTranslationError,
  explanation, explaining, explainError, pressing,
} = lookup

const sentenceCounts = new Map<number, number>()
let words: HTMLElement[] = []
let activeBookId = 0
let requestId = 0
let failedChapter: number | null = null
let lastScrollTop = 0
let saveTimer: number | undefined
let saves = Promise.resolve()
let lastPosition: Progress | null = null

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
  if (!scroll || !current) return

  const viewport = scroll.getBoundingClientRect()
  let anchor: HTMLElement | undefined
  for (const word of words) {
    const bounds = word.getBoundingClientRect()
    if (bounds.top >= viewport.bottom) break
    anchor = word
    if (bounds.bottom > viewport.top) break
  }
  const count = sentenceCounts.get(current.index) ?? 0
  const maxScroll = scroll.scrollHeight - scroll.clientHeight
  const atEnd = maxScroll > 0 && scroll.scrollTop >= maxScroll - 1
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

async function loadChapter(index: number, restoreSentence = 0, saveOnLoad = false) {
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
    chapter.value = { ...content, index }
    await nextTick()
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
    lastScrollTop = scrollEl.value.scrollTop
    if (saveOnLoad) saveProgress(index, 0)
  } catch {
    if (request !== requestId) return
    failedChapter = saveOnLoad ? index : null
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

function selectChapter(index: number) {
  drawerOpen.value = false
  if (index === chapter.value?.index) {
    requestId++
    loading.value = false
    failedChapter = null
    loadError.value = ''
  } else {
    void loadChapter(index, 0, true)
  }
}

function retryLoad() {
  if (failedChapter === null) void openBook(bookId.value)
  else void loadChapter(failedChapter, 0, true)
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

onBeforeUnmount(() => {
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
        @click="lookup.click"
        @dblclick="lookup.doubleClick"
        @pointerdown="lookup.pointerDown"
        @pointermove="lookup.pointerMove"
        @pointerup="lookup.pointerEnd"
        @pointercancel="lookup.pointerEnd"
        @contextmenu="lookup.contextMenu"
        v-html="chapter.html"
      />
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
        @translate="lookup.translateSelected"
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
        @explain="lookup.explain"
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

.reader-body {
  max-width: min(var(--reader-page-width, 42em), 720px);
  margin-inline: auto;
  padding: 16px;
  font: var(--reader-font-size, 17px) / var(--reader-line-height, 1.85) var(--font-reading);
  background: var(--reader-paper, var(--gh-bg));
  overflow-wrap: anywhere;
}

.reader-body :deep(p) { margin: 0 0 var(--reader-para-gap, 1em); }
.reader-body :deep(img) { max-width: 100%; height: auto; }
.reader-body :deep(a) { color: var(--gh-accent); }
.reader-body :deep(.reader-word-selected) { background: var(--gh-sel); color: var(--gh-selection-fg, var(--gh-fg)); }
.reader-body.is-pressing { user-select: none; -webkit-user-select: none; -webkit-touch-callout: none; }
</style>
