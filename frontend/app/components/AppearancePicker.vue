<script setup lang="ts">
import { onScopeDispose, ref } from 'vue'
import { useNuxtApp } from '#app'
import { useColorMode } from '#imports'
import { catalog, defaultTheme } from '#build/dcompose-theme-catalog'
import UFormField from '@nuxt/ui/components/FormField.vue'
import USelect from '@nuxt/ui/components/Select.vue'
import USelectMenu from '@nuxt/ui/components/SelectMenu.vue'

const color = useColorMode()
const { selected, select, showPreview } = useNuxtApp().$appearance
const open = ref(false)
const modes = [
  { label: 'System', value: 'system', icon: 'i-lucide-monitor' },
  { label: 'Light', value: 'light', icon: 'i-lucide-sun' },
  { label: 'Dark', value: 'dark', icon: 'i-lucide-moon' },
]
const themes = [{ id: defaultTheme, label: 'Default' }, ...catalog]
onScopeDispose(() => showPreview())
</script>

<template>
  <div class="grid gap-4">
    <UFormField label="Color mode">
      <USelect v-model="color.preference" :items="modes" size="md" class="w-full" />
    </UFormField>
    <UFormField label="Theme">
      <USelectMenu
        v-model:open="open"
        :model-value="selected"
        :items="themes"
        value-key="id"
        highlight-on-hover
        size="md"
        class="w-full"
        @highlight="showPreview(open ? $event?.value : undefined)"
        @update:open="(value) => !value && showPreview()"
        @update:model-value="select"
      >
        <template #item-leading="{ item }">
          <span
            :data-dcompose-theme="defaultTheme === item.id ? undefined : item.id"
            class="theme-swatch flex gap-1 rounded-sm border p-1"
            aria-hidden="true"
          >
            <span class="size-2 rounded-full bg-(--swatch-text)" />
            <span class="size-2 rounded-full bg-(--swatch-accent)" />
          </span>
        </template>
      </USelectMenu>
    </UFormField>
  </div>
</template>
