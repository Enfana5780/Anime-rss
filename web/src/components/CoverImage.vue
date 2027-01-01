<template>
  <div ref="target" class="cover-image">
    <img v-if="src" :src="src" :alt="title" decoding="async" @error="clearImage" />
    <div v-else class="cover-fallback" aria-hidden="true">{{ title.slice(0, 1) }}</div>
  </div>
</template>

<script>
// Share a small queue between the grid and the dialog. Leave same-origin
// connections free for navigation, even behind an HTTP/1.1 NAS gateway.
const queued = new Set()
let active = 0
function pump() {
  while (active < 3 && queued.size) {
    const next = queued.values().next().value
    queued.delete(next)
    active++
    next().finally(() => { active--; pump() })
  }
}
</script>

<script setup>
import { ref, watch } from 'vue'
import { coverURL } from '../api'

const props = defineProps({ id: Number, title: { type: String, default: '' } })
const target = ref(null)
const src = ref('')

function clearImage() {
  if (src.value) URL.revokeObjectURL(src.value)
  src.value = ''
}

watch([target, () => props.id], ([element, id], _, cleanup) => {
  if (!element || !id) return
  let current
  const load = async () => {
    const controller = new AbortController()
    current = controller
    const timer = setTimeout(() => controller.abort(), 11000)
    try {
      const res = await fetch(coverURL(id), { signal: controller.signal, priority: 'low' })
      if (!res.ok) return
      const image = await res.blob()
      if (!controller.signal.aborted) src.value = URL.createObjectURL(image)
    } catch {
      // Keep the title placeholder on network errors or a route change.
    } finally {
      clearTimeout(timer)
      if (current === controller) current = null
    }
  }
  const cancel = () => {
    queued.delete(load)
    current?.abort()
    current = null
  }
  let disposed = false
  const update = (visible) => {
    if (disposed || src.value) return
    if (!visible) return cancel()
    if (!current) {
      queued.add(load)
      pump()
    }
  }
  const observer = window.IntersectionObserver && new IntersectionObserver(
    entries => update(entries[entries.length - 1].isIntersecting),
  )
  if (observer) observer.observe(element)
  else update(true)
  cleanup(() => {
    disposed = true
    observer?.disconnect()
    cancel()
    clearImage()
  })
}, { flush: 'post' })
</script>

<style scoped>
.cover-image { width: 100%; overflow: hidden; }
.cover-image:not(.poster) { height: 100%; }
.cover-image img { display: block; width: 100%; height: 100%; object-fit: cover; }
</style>
