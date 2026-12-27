<script setup lang="ts">
import type { Explanation } from '../api/types'

defineProps<{
  sentence: string
  translation: string | null
  explanation: Explanation | null
  loading: boolean
  error: string | null
  explaining: boolean
  explainError: string | null
  explicitOnline?: boolean
}>()
const emit = defineEmits<{ explain: []; translate: [] }>()
</script>

<template>
  <article aria-label="句子翻译">
    <h2>句子翻译</h2>
    <p class="sentence" lang="en">{{ sentence }}</p>
    <p v-if="loading" role="status">正在翻译…</p>
    <p v-else-if="error" role="status">{{ error }}</p>
    <p v-else>{{ translation }}</p>
    <button v-if="explicitOnline && !translation" type="button" :disabled="loading" @click="emit('translate')">在线翻译</button>
    <button v-if="!explanation" type="button" :disabled="explaining" @click="emit('explain')">
      {{ explaining ? '正在精讲…' : 'AI 精讲' }}
    </button>
    <p v-if="explainError" role="status">{{ explainError }}</p>
    <div v-if="explanation" class="explanation">
      <h3>句子结构</h3>
      <p>{{ explanation.structure || '暂无' }}</p>
      <h3>固定搭配</h3>
      <p>{{ explanation.collocations || '暂无' }}</p>
    </div>
  </article>
</template>

<style scoped>
h2 { margin: 0 0 8px; font-size: 16px; }
h3 { margin: 12px 0 4px; font-size: 14px; }
p { margin: 0 0 12px; white-space: pre-wrap; overflow-wrap: anywhere; }
.sentence { font: 17px / 1.5 var(--font-reading); }
button {
  min-height: 44px;
  padding: 0 12px;
  background: var(--gh-bg);
  color: var(--gh-accent);
  border: 1px solid var(--gh-border);
  border-radius: 6px;
  font: inherit;
  cursor: pointer;
}
</style>
