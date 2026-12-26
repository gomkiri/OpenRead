<script setup lang="ts">
import type { Preferences } from '../api/types'

defineProps<{ prefs: Preferences }>()
const emit = defineEmits<{
  preview: [patch: Partial<Preferences>]
  update: [patch: Partial<Preferences>]
}>()

const sliders = [
  { key: 'font_size', label: '字号', min: 14, max: 28, step: 1, unit: 'px' },
  { key: 'line_height', label: '行距', min: 1.5, max: 2.2, step: 0.05, unit: '' },
  { key: 'para_gap', label: '段距', min: 0.5, max: 1.5, step: 0.1, unit: 'em' },
  { key: 'page_width', label: '页宽', min: 32, max: 52, step: 1, unit: 'em' },
] as const

const themes = [
  { value: 'light', label: '白' },
  { value: 'sepia', label: '米黄' },
  { value: 'dark-soft', label: '暗色' },
  { value: 'dark', label: '黑色' },
] as const

function adjustment(key: (typeof sliders)[number]['key'], event: Event): Partial<Preferences> {
  return { [key]: (event.target as HTMLInputElement).valueAsNumber }
}
</script>

<template>
  <section class="reader-panel prefs-panel" aria-label="阅读设置">
    <div v-for="slider in sliders" :key="slider.key" class="preference">
      <div class="preference-row">
        <label :for="`reader-${slider.key}`">{{ slider.label }}</label>
        <span aria-hidden="true">{{ prefs[slider.key] }}{{ slider.unit }}</span>
      </div>
      <input
        :id="`reader-${slider.key}`"
        type="range"
        :min="slider.min"
        :max="slider.max"
        :step="slider.step"
        :value="prefs[slider.key]"
        @input="emit('preview', adjustment(slider.key, $event))"
        @change="emit('update', adjustment(slider.key, $event))"
      />
    </div>
    <fieldset>
      <legend>背景</legend>
      <label v-for="theme in themes" :key="theme.value">
        <input
          type="radio"
          name="reader-theme"
          :value="theme.value"
          :checked="prefs.theme === theme.value"
          @change="emit('update', { theme: theme.value })"
        />
        {{ theme.label }}
      </label>
    </fieldset>
  </section>
</template>

<style scoped>
.preference { display: block; margin-block-end: 12px; }
.preference-row { display: flex; justify-content: space-between; }
.preference-row span { color: var(--gh-fg-muted); }
.preference input { width: 100%; margin: 6px 0 0; accent-color: var(--gh-accent); }
fieldset { display: flex; flex-wrap: wrap; gap: 4px 12px; border: 0; padding: 0; margin: 0; }
fieldset label { display: inline-flex; align-items: center; min-height: 44px; gap: 4px; }
fieldset input { accent-color: var(--gh-accent); }
</style>
