<script setup lang="ts">
import { computed } from 'vue'
import { LEVELS, includedLevels } from '../lib/levels'
import type { Preferences } from '../api/types'

const props = defineProps<{ current: Preferences['level'] }>()
const emit = defineEmits<{ select: [level: Preferences['level']] }>()
const included = computed(() => includedLevels(props.current))
</script>

<template>
  <section class="reader-panel level-panel" aria-label="词汇等级">
    <p>下划线颜色对应词汇等级。<br />所选等级包含更低等级。</p>
    <div class="level-options">
      <button
        v-for="level in LEVELS"
        :key="level.tag"
        type="button"
        :aria-pressed="level.tag === current"
        :class="{ included: included.includes(level.tag) }"
        @click="emit('select', level.tag)"
      >
        <span>{{ level.label }}</span>
        <span class="level-swatch" :class="`lv-${level.tag}`" aria-hidden="true"></span>
      </button>
    </div>
  </section>
</template>

<style scoped>
.level-panel { max-width: 220px; }
p { margin: 0 0 8px; color: var(--gh-fg-muted); font-size: 13px; line-height: 1.5; }
.level-options { display: grid; }
button {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 30px 12px;
  align-items: center;
  gap: 12px;
  min-height: 44px;
  border: 0;
  padding: 4px 12px;
  background: var(--gh-bg);
  color: var(--gh-fg-muted);
  font: inherit;
  font-size: 14px;
  text-align: start;
  cursor: pointer;
}
button + button { border-top: 1px solid var(--gh-border-muted); }
button.included { color: var(--gh-fg); }
button:hover { background: var(--gh-canvas); }
button:focus-visible { outline: 2px solid var(--gh-accent); outline-offset: -2px; }
button[aria-pressed="true"] {
  background: var(--gh-accent-muted);
  font-weight: 600;
}
button[aria-pressed="true"]::after {
  content: '';
  justify-self: center;
  width: 6px;
  height: 10px;
  border: solid var(--gh-accent);
  border-width: 0 2px 2px 0;
  transform: rotate(45deg);
}
</style>
