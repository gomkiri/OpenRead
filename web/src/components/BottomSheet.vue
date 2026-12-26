<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'

const props = defineProps<{ open: boolean; expanded?: boolean }>()
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement | null>(null)
let drag: { id: number; y: number } | null = null
let backdropPress = false

watch(() => props.open, async (open) => {
  backdropPress = false
  drag = null
  await nextTick()
  const element = dialog.value
  if (!element || open !== props.open) return
  if (open && !element.open) element.showModal()
  if (!open && element.open) element.close()
}, { immediate: true })

function startBackdropPress(event: PointerEvent) {
  backdropPress = event.target === event.currentTarget
}

function closeFromBackdrop() {
  // A touch released after a long press can synthesize a click on the new backdrop.
  if (backdropPress) emit('close')
  backdropPress = false
}

function startDrag(event: PointerEvent) {
  drag = { id: event.pointerId, y: event.clientY }
  const grip = event.currentTarget as HTMLElement
  grip.setPointerCapture?.(event.pointerId)
}

function finishDrag(event: PointerEvent) {
  if (drag?.id === event.pointerId && event.clientY - drag.y > 40) emit('close')
  drag = null
}
</script>

<template>
  <dialog
    ref="dialog"
    class="bottom-sheet"
    aria-label="阅读详情"
    @pointerdown="startBackdropPress"
    @click.self="closeFromBackdrop"
    @cancel.prevent="emit('close')"
  >
    <div class="sheet-content" :class="{ expanded }">
      <div
        class="sheet-grip"
        aria-hidden="true"
        @pointerdown="startDrag"
        @pointerup="finishDrag"
        @pointercancel="drag = null"
      ><span /></div>
      <div class="sheet-body"><slot /></div>
    </div>
  </dialog>
</template>

<style scoped>
.bottom-sheet {
  position: fixed;
  inset: auto 0 0;
  width: min(100%, 720px);
  max-width: none;
  max-height: 100%;
  margin: 0 auto;
  padding: 0;
  border: 0;
  border-radius: 8px 8px 0 0;
  background: var(--gh-bg);
  color: var(--gh-fg);
}
.bottom-sheet[open] { animation: rise 160ms ease-out; }
.bottom-sheet::backdrop { background: rgba(31, 35, 40, .4); }
.sheet-content { display: flex; flex-direction: column; max-height: 55dvh; }
.sheet-content.expanded { height: 55dvh; }
.sheet-grip { display: grid; place-items: center; min-height: 28px; cursor: grab; touch-action: none; }
.sheet-grip span { width: 36px; height: 4px; border-radius: 4px; background: var(--gh-fg-subtle); }
.sheet-body { overflow-y: auto; overscroll-behavior: contain; padding: 0 16px 20px; }
@keyframes rise { from { transform: translateY(100%); } }
@media (prefers-reduced-motion: reduce) { .bottom-sheet[open] { animation: none; } }
</style>
