<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import type { WordInfo } from '../api/types'
import { LEVELS } from '../lib/levels'

const props = defineProps<{
  word: string
  info: WordInfo | null
  loading: boolean
  error: string | null
  machineTranslation: string | null
  machineError: string | null
  explicitOnline?: boolean
}>()
const emit = defineEmits<{ translate: []; translateWord: [] }>()
const showDefinitions = ref(false)
const definitionsId = useId()

function definitionLines(value = '') {
  return value.split(/\r?\n|\\n/).map((line) => line.trim()).filter(Boolean).map((line) => {
    const prefix = /^([a-z]+(?:\.[a-z]+)*\.)\s*/i.exec(line)
    return { part: prefix?.[1], text: prefix ? line.slice(prefix[0].length) : line }
  })
}

const definitions = computed(() => definitionLines(props.info?.definition))
const translations = computed(() => definitionLines(props.info?.translation))
const levels = computed(() => LEVELS.filter(({ tag }) => props.info?.levels.includes(tag)))

function comparableWord(word: string) {
  return word.toLowerCase().replaceAll('’', "'")
}

const entryLabel = computed(() => {
  if (!props.info) return ''
  if (props.info.suffix_removed) return '词典词条'
  return comparableWord(props.info.word) !== comparableWord(props.word) ? '原形' : ''
})

const phonetic = computed(() => {
  const value = props.info?.phonetic.trim()
  if (!value || /\/[^/]+\/|\[[^\]]+\]/.test(value)) return value
  return '/' + value + '/'
})
</script>

<template>
  <article aria-label="词义">
    <h2><i>{{ word }}</i></h2>
    <p v-if="loading" role="status">{{ error ? '正在机器翻译…' : '正在查词…' }}</p>
    <p v-if="error" role="status">{{ error }}</p>
    <p v-if="machineError" role="status">{{ machineError }}</p>
    <div v-if="machineTranslation" aria-label="机器翻译" role="status">
      <p class="word-meta">机器翻译</p>
      <p>{{ machineTranslation }}</p>
    </div>
    <template v-if="info">
      <p v-if="entryLabel || phonetic" class="word-meta">
        <span v-if="entryLabel">{{ entryLabel }} <span lang="en">{{ info.word }}</span></span>
        <span v-if="phonetic">{{ phonetic }}</span>
      </p>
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
    <div class="word-actions">
      <button v-if="explicitOnline && error && !machineTranslation" type="button" :disabled="loading" @click="emit('translateWord')">在线翻译</button>
      <button type="button" @click="emit('translate')">翻译整句</button>
      <button
        v-if="definitions.length"
        type="button"
        :aria-expanded="showDefinitions"
        :aria-controls="definitionsId"
        @click="showDefinitions = !showDefinitions"
      >{{ showDefinitions ? '收起英文释义' : '英文释义' }}</button>
    </div>
    <ul v-if="definitions.length" v-show="showDefinitions" :id="definitionsId" aria-label="英文释义" lang="en">
      <li v-for="({ part, text }, index) in definitions" :key="index">
        <span v-if="part" class="part-of-speech">{{ part }}</span> {{ text }}
      </li>
    </ul>
  </article>
</template>

<style scoped>
h2 { margin: 0 0 6px; font-size: 20px; font-family: var(--font-reading); }
ul { padding: 0; margin: 8px 0; list-style: none; }
li { margin: 4px 0; }
.word-meta, .word-levels { color: var(--gh-fg-muted); }
.word-meta { margin: 0; }
.word-meta > span + span { margin-inline-start: 8px; }
.part-of-speech { color: var(--gh-fg-muted); font-style: italic; }
.word-levels { display: flex; flex-wrap: wrap; gap: 12px; font-size: 13px; }
.level-dot { display: inline-block; width: 7px; height: 7px; margin-inline-end: 4px; border-radius: 50%; }
.word-actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 8px; }
button {
  min-height: 44px;
  padding: 0 12px;
  border: 1px solid var(--gh-border);
  border-radius: 6px;
  color: var(--gh-accent);
  background: var(--gh-bg);
  font: inherit;
  cursor: pointer;
}
</style>
