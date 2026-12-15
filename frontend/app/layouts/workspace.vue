<script setup lang="ts">
import { storeToRefs } from 'pinia'
import { NuxtLayout } from '#components'
import UAlert from '@nuxt/ui/components/Alert.vue'
import UButton from '@nuxt/ui/components/Button.vue'
import KadoPose from '~/components/KadoPose.vue'
import { useWorkspaceStore } from '~/store/workspace'

const workspace = useWorkspaceStore()
const { nodes, ready, error, streamError } = storeToRefs(workspace)
</script>

<template>
  <NuxtLayout name="default">
    <div class="min-w-0 space-y-5">
      <UAlert
        v-if="error || streamError"
        :color="error ? 'error' : 'warning'"
        variant="soft"
        :title="error || streamError"
      />
      <section
        v-else-if="ready && 0 === nodes.length"
        class="flex flex-col items-center gap-4 py-12 text-center"
      >
        <KadoPose class="size-40" />
        <h1 class="text-xl font-semibold text-highlighted">Connect your first node</h1>
        <UButton icon="i-lucide-plus" @click="workspace.openSettings('nodes')">Add node</UButton>
      </section>

      <div class="min-w-0">
        <div v-if="!ready" class="app-frame space-y-4 p-5" aria-label="Loading stacks">
          <div class="h-6 w-48 animate-pulse rounded bg-elevated" />
          <div class="h-48 animate-pulse rounded bg-elevated/50" />
        </div>
        <slot v-else-if="0 < nodes.length" />
      </div>
    </div>
  </NuxtLayout>
</template>
