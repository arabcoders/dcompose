<script setup lang="ts">
import UButton from '@nuxt/ui/components/Button.vue'
import UPopover from '@nuxt/ui/components/Popover.vue'
import UTooltip from '@nuxt/ui/components/Tooltip.vue'
import AppearancePicker from '~/components/AppearancePicker.vue'
</script>

<template>
  <UPopover :content="{ align: 'end' }">
    <UTooltip text="Appearance">
      <UButton
        icon="i-lucide-palette"
        color="neutral"
        variant="ghost"
        square
        aria-label="Appearance"
      />
    </UTooltip>
    <template #content>
      <AppearancePicker class="w-64 max-w-[calc(100vw-2rem)] p-4" />
    </template>
  </UPopover>
</template>
