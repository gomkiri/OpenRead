<script setup lang="ts">
import { computed } from 'vue'
import type { WordInfo } from '../api/types'
import { LEVELS } from '../lib/levels'

const props = defineProps<{ word: string; info: WordInfo | null; loading: boolean; error: string | null }>()
const emit = defineEmits<{ translate: [] }>()

function definitionLines(value = '') {
  return value.split(/\r?\n|\\n/).map((line) => line.trim()).filter(Boolean).map((line) => {
    const prefix = /^([a-z]+(?:\.[a-z]+)*\.)\s*/i.exec(line)
    return { part: prefix?.[1], text: prefix ? line.slice(prefix[0].length) : line }
  })
}

const definitions = computed(() => definitionLines(props.info?.definition))
const translations = computed(() => definitionLines(props.info?.translation))
const levels = computed(() => LEVELS.filter(({ tag }) => props.info?.levels.includes(tag)))
</script>

<template>
  <article aria-label="词义">
    <h2><i>{{ word }}</i></h2>
    <p v-if="loading" role="status">正在查词…</p>
    <p v-else-if="error" role="status">{{ error }}</p>
    <template v-else-if="info">
      <p v-if="info.word !== word || info.phonetic" class="word-meta">
        <span v-if="info.word !== word">{{ info.word }} </span>
        <span v-if="info.phonetic">{{ info.phonetic }}</span>
      </p>
      <ul v-if="definitions.length" aria-label="英文释义">
        <li v-for="({ part, text }, index) in definitions" :key="index">
          <span v-if="part" class="part-of-speech">{{ part }}</span> {{ text }}
        </li>
      </ul>
      <ul v-if="translations.length" aria-label="中文翻译">
        <li v-for="({ part, text }, index) in translations" :key="index">
          <span v-if="part" class="part-of-speech">{{ part }}</span> {{ text }}
        </li>
      </ul>
      <ul v-if="levels.length" class="word-levels" aria-label="词汇等级">
        <li v-for="level in levels" :key="level.tag">
          <span class="level-dot" :style="{ background: level.color }" aria-hidden="true" />{{ level.label }}
        </li>
      </ul>
    </template>
    <button type="button" @click="emit('translate')">翻译整句</button>
  </article>
</template>

<style scoped>
h2 { margin: 0 0 6px; font-size: 20px; font-family: var(--font-reading); }
ul { padding: 0; margin: 8px 0; list-style: none; }
li { margin: 4px 0; }
.word-meta, .word-levels { color: var(--gh-fg-muted); }
.word-meta { margin: 0; }
.part-of-speech { color: var(--gh-fg-muted); font-style: italic; }
.word-levels { display: flex; flex-wrap: wrap; gap: 12px; font-size: 13px; }
.level-dot { display: inline-block; width: 7px; height: 7px; margin-inline-end: 4px; border-radius: 50%; }
button {
  min-height: 44px;
  margin-top: 8px;
  padding: 0 12px;
  border: 1px solid var(--gh-border);
  border-radius: 6px;
  color: var(--gh-accent);
  background: var(--gh-bg);
  font: inherit;
  cursor: pointer;
}
</style>
