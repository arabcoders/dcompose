<script setup lang="ts">
import { computed } from 'vue'
import type { KadoPoseName } from '~/types'

const props = withDefaults(defineProps<{ pose?: KadoPoseName; face?: boolean }>(), {
  pose: 'default',
  face: false,
})
const art = import.meta.glob<string>('../assets/brand/*.svg', {
  query: '?raw',
  import: 'default',
  eager: true,
})
const svg = computed(() => {
  const name = props.pose.startsWith('dagent-')
    ? props.pose
    : `${props.face ? 'face' : 'kadox'}-${props.pose}`
  return art[`../assets/brand/${name}.svg`]
})
</script>

<template>
  <span class="block shrink-0 [&>svg]:size-full" aria-hidden="true" v-html="svg" />
</template>
