<script setup lang="ts">
import { computed } from 'vue'
import UTooltip from '@nuxt/ui/components/Tooltip.vue'
import type { NodeHealth } from '~/types'
import { formatAgentVersion } from '~/utils/node'

const props = defineProps<{ health: NodeHealth | undefined }>()
const version = computed(() => formatAgentVersion(props.health))
const details = computed(() =>
  [
    ['Commit', props.health?.commit_sha?.slice(0, 7)],
    ['Build date', props.health?.build_date],
    ['Branch', props.health?.branch],
  ]
    .filter(([, value]) => value && 'unknown' !== value)
    .map(([label, value]) => `${label}: ${value}`)
    .join('\n'),
)
</script>

<template>
  <UTooltip
    v-if="details"
    :text="details"
    :content="{ align: 'start' }"
    :ui="{ content: 'z-50 h-auto max-w-sm', text: 'whitespace-pre-line wrap-anywhere' }"
  >
    <span
      tabindex="0"
      class="wrap-anywhere font-mono text-default underline decoration-dotted underline-offset-2"
    >
      {{ version }}
    </span>
  </UTooltip>
  <span v-else class="wrap-anywhere font-mono text-default">{{ version }}</span>
</template>
