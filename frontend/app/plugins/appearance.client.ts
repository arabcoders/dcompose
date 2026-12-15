import { defineNuxtPlugin } from '#app'
import { useStorage } from '@vueuse/core'
import { computed, ref, watchEffect } from 'vue'
import { catalog, defaultTheme, storageKey } from '#build/dcompose-theme-catalog'

export default defineNuxtPlugin(() => {
  const ids = new Set([defaultTheme, ...catalog.map(({ id }) => id)])
  const saved = useStorage(storageKey, defaultTheme, undefined, { writeDefaults: false })
  const selected = computed(() => (ids.has(saved.value) ? saved.value : defaultTheme))
  const preview = ref<string>()
  const active = computed(() => preview.value ?? selected.value)

  const showPreview = (id?: string) => {
    preview.value = id && ids.has(id) ? id : undefined
  }

  const select = (id?: string) => {
    if (id && ids.has(id)) {
      saved.value = id
    }
    showPreview()
  }

  watchEffect(() => {
    if (defaultTheme === active.value) {
      delete document.documentElement.dataset.dcomposeTheme
    } else {
      document.documentElement.dataset.dcomposeTheme = active.value
    }
  })

  return { provide: { appearance: { active, selected, showPreview, select } } }
})
