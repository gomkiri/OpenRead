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
    <p>选中的等级会自动包含所有更简单的等级。</p>
    <div class="level-options">
      <button
        v-for="level in LEVELS"
        :key="level.tag"
        type="button"
        :aria-pressed="level.tag === current"
        :class="{ included: included.includes(level.tag) }"
        @click="emit('select', level.tag)"
      >{{ level.label }}</button>
    </div>
  </section>
</template>

<style scoped>
p { margin: 0 0 8px; color: var(--gh-fg-muted); font-size: 13px; }
.level-options { display: flex; flex-wrap: wrap; gap: 6px; }
button {
  min-height: 44px;
  border: 1px solid var(--gh-border);
  border-radius: 14px;
  padding: 4px 12px;
  background: var(--gh-bg);
  color: var(--gh-fg-muted);
  cursor: pointer;
}
button.included { background: var(--gh-canvas); color: var(--gh-fg); }
button[aria-pressed="true"] { color: var(--gh-bg); background: var(--gh-fg); }
</style>
