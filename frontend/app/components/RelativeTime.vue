<script lang="ts">
import UTooltip from '@nuxt/ui/components/Tooltip.vue'
import { createSharedComposable, useNow } from '@vueuse/core'
import { computed, ref } from 'vue'
import { formatExactTime, formatRelativeTime } from '~/utils/time'

const useClock = createSharedComposable(() => useNow({ interval: 1000 }))
</script>

<script setup lang="ts">
defineOptions({ inheritAttrs: false })
const props = defineProps<{ timestamp: string | null }>()
const now = useClock()
const open = ref(false)
const exactTime = computed(() => (props.timestamp ? formatExactTime(props.timestamp) : ''))
const relativeLabel = computed(() =>
  props.timestamp ? formatRelativeTime(props.timestamp, now.value.getTime()) : '',
)
</script>

<template>
  <UTooltip
    v-if="timestamp && exactTime"
    v-model:open="open"
    :text="exactTime"
    disable-closing-trigger
  >
    <button v-bind="$attrs" type="button" class="cursor-help" @click.stop="open = true">
      <time :datetime="timestamp">{{ relativeLabel }}</time>
    </button>
  </UTooltip>
  <span v-else v-bind="$attrs">{{ null === timestamp ? 'Not recorded' : 'Unknown' }}</span>
</template>
