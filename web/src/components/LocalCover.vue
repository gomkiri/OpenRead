<script setup lang="ts">
import { ref, watch } from 'vue'
import { localImage } from '../lib/localImage'

const props = defineProps<{ path: string }>()
const emit = defineEmits<{ error: [] }>()
const src = ref('')

watch(() => props.path, async (path, _, onCleanup) => {
  const pending = new AbortController()
  onCleanup(() => {
    pending.abort()
    if (src.value) URL.revokeObjectURL(src.value)
    src.value = ''
  })
  try {
    const url = await localImage(path, pending.signal)
    if (pending.signal.aborted) URL.revokeObjectURL(url)
    else src.value = url
  } catch {
    if (!pending.signal.aborted) emit('error')
  }
}, { immediate: true })
</script>

<template>
  <img v-if="src" :src="src" alt="" @error="emit('error')" />
</template>
