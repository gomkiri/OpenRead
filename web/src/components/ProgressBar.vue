<script setup lang="ts">
defineProps<{ percent: number }>()
</script>

<template>
  <div class="progress-track"><div class="progress-fill" :style="{ width: `${Math.min(100, Math.max(0, percent))}%` }" /></div>
</template>

<style scoped>
.progress-track { height: 4px; background: var(--gh-border-muted); border-radius: 2px; overflow: hidden; }
.progress-fill { height: 4px; background: var(--gh-green); border-radius: 2px; }
</style>
