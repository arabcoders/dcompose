<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { createReusableTemplate } from '@vueuse/core'
import { useRoute } from '#app'
import { NuxtLink } from '#components'
import UAlert from '@nuxt/ui/components/Alert.vue'
import UBadge from '@nuxt/ui/components/Badge.vue'
import UButton from '@nuxt/ui/components/Button.vue'
import UCheckbox from '@nuxt/ui/components/Checkbox.vue'
import UDropdownMenu from '@nuxt/ui/components/DropdownMenu.vue'
import UIcon from '@nuxt/ui/components/Icon.vue'
import UPopover from '@nuxt/ui/components/Popover.vue'
import UTooltip from '@nuxt/ui/components/Tooltip.vue'
import KadoPose from '~/components/KadoPose.vue'
import type { StackListProps, StackRuntime, WorkspaceNode, WorkspaceStack } from '~/types'
import { useDialog } from '~/composables/useDialog'
import { useWorkspaceStore } from '~/store/workspace'
import { notification } from '~/utils'
import {
  compareStacks,
  imageChecksEnabled,
  stackKey,
  stackSortStatus,
  stackStatusLabel,
} from '~/utils/stacks'

const props = withDefaults(defineProps<StackListProps>(), { compact: false })
const emit = defineEmits<{ selected: [] }>()
const route = useRoute()
const workspace = useWorkspaceStore()
const { confirmDialog } = useDialog()
const collapsed = defineModel<Record<string, boolean>>('collapsed', { required: true })
const nodeIndicators = {
  connected: { pose: 'dagent-online', label: 'Connected', color: 'text-success' },
  loading: { pose: 'dagent-working', label: 'Connecting', color: 'text-warning' },
  reconnecting: { pose: 'dagent-working', label: 'Reconnecting', color: 'text-warning' },
  unavailable: { pose: 'dagent-offline', label: 'Unavailable', color: 'text-error' },
  paused: { pose: 'dagent-offline', label: 'Paused', color: 'text-muted' },
} as const

const stackIndicators = {
  running: { pose: 'happy', color: 'text-success' },
  partial: { pose: 'focused', color: 'text-warning' },
  stopped: { pose: 'idle', color: 'text-error' },
  draft: { pose: 'default', color: 'text-muted' },
  unknown: { pose: 'offline', color: 'text-muted' },
} as const

const stackIndicator = (node: WorkspaceNode, stack: WorkspaceStack) => {
  if ('connected' !== node.connection) {
    return { ...stackIndicators.unknown, label: 'Unverified' }
  }
  if (stack.loading || stack.busy) {
    return {
      pose: 'updating',
      color: 'text-info',
      label: stack.loading ? 'Loading' : 'Busy',
    } as const
  }
  if (stack.error) {
    return { pose: 'error', color: 'text-error', label: 'Error' } as const
  }
  return { ...stackIndicators[stack.status], label: stackStatusLabel(stack.status) }
}

const hasImageUpdates = (stack: StackRuntime) =>
  stack.services.some(
    (service) => imageChecksEnabled(service) && 'available' === service.image_update?.status,
  )
const autoUpdateCount = (stack: StackRuntime) =>
  stack.services.filter((service) => service.auto_update).length
const filtering = computed(() => props.search || 'all' !== props.status)
const filteredNodes = computed(() =>
  props.nodes.map((node) => {
    const stacks = node.stacks
      .filter(
        (stack) =>
          stack.name.includes(props.search.trim().toLowerCase()) &&
          ('all' === props.status ||
            ('updates' === props.status
              ? hasImageUpdates(stack)
              : stackSortStatus(stack) === props.status)),
      )
      .sort(compareStacks)
      .map((stack) => ({ ...stack, indicator: stackIndicator(node, stack) }))

    return {
      ...node,
      stacks,
      indicator: nodeIndicators[node.connection],
      updateCount: stacks.filter(hasImageUpdates).length,
    }
  }),
)
const [DefineStacks, ReuseStacks] = createReusableTemplate<{
  node: (typeof filteredNodes.value)[number]
  select: () => void
}>()

const bulkActions = [
  { action: 'update', label: 'Update', icon: 'i-lucide-cloud-download' },
  { action: 'start', label: 'Start', icon: 'i-lucide-play' },
  { action: 'stop', label: 'Stop', icon: 'i-lucide-square' },
  { action: 'restart', label: 'Restart', icon: 'i-lucide-rotate-cw' },
] as const
type BulkAction = (typeof bulkActions)[number]

const checked = ref(new Set<string>())
const submitting = ref(false)
const shown = computed(() =>
  props.compact
    ? []
    : filteredNodes.value
        .filter((node) => !collapsed.value[node.id])
        .flatMap((node) =>
          node.stacks.map((stack) => ({ node, stack, key: stackKey(node.id, stack.name) })),
        ),
)
const selection = computed(() => shown.value.filter(({ key }) => checked.value.has(key)))
const allChecked = computed(() =>
  0 === selection.value.length
    ? false
    : selection.value.length === shown.value.length
      ? true
      : 'indeterminate',
)

watch(shown, (stacks) => {
  const visibleKeys = new Set(stacks.map(({ key }) => key))
  for (const key of checked.value) {
    if (!visibleKeys.has(key)) {
      checked.value.delete(key)
    }
  }
})

const selectShown = (value: boolean) => {
  checked.value = new Set(value ? shown.value.map(({ key }) => key) : [])
}

const toggleStack = (key: string, value: boolean) => {
  if (value) {
    checked.value.add(key)
  } else {
    checked.value.delete(key)
  }
}

const canRun = (action: BulkAction['action'], node: WorkspaceNode, stack: WorkspaceStack) => {
  if (
    'connected' !== node.connection ||
    'unknown' === stack.status ||
    stack.loading ||
    stack.busy ||
    stack.error ||
    workspace.isSubmitting(node.id, stack.name)
  ) {
    return false
  }

  const running = stack.services.some((service) => 'running' === service.state)
  if ('stop' === action || 'restart' === action) {
    return running
  }
  return 'start' !== action || !running
}

const bulkMenu = computed(() =>
  bulkActions.map((item) => {
    const count = selection.value.filter(({ node, stack }) =>
      canRun(item.action, node, stack),
    ).length
    return {
      label: `${item.label} (${count})`,
      icon: item.icon,
      disabled: 0 === count || submitting.value,
      onSelect: () => void runBulk(item),
    }
  }),
)

const runBulk = async ({ action, label }: BulkAction) => {
  if (submitting.value) {
    return
  }
  const targets = selection.value.filter(({ node, stack }) => canRun(action, node, stack))
  if (0 === targets.length) {
    return
  }

  submitting.value = true
  try {
    const skipped = selection.value.length - targets.length
    const stackCount = `${targets.length} ${1 === targets.length ? 'stack' : 'stacks'}`
    const confirmed = await confirmDialog({
      title: `${label} ${stackCount}?`,
      message:
        0 < skipped
          ? `${skipped} selected ${1 === skipped ? 'stack is' : 'stacks are'} unavailable for this action.`
          : undefined,
      confirmText: label,
    })
    if (!confirmed.status) {
      return
    }

    const confirmedKeys = new Set(selection.value.map(({ key }) => key))
    let submitted = 0
    let skippedCount = skipped
    const rejected: Array<string> = []
    for (const target of targets) {
      const node = props.nodes.find(({ id }) => target.node.id === id)
      const stack = node?.stacks.find(({ name }) => target.stack.name === name)
      if (!node || !stack || !confirmedKeys.has(target.key) || !canRun(action, node, stack)) {
        skippedCount++
        continue
      }
      try {
        await workspace.runAction(node.id, stack.name, action)
        submitted++
        checked.value.delete(target.key)
      } catch (cause) {
        const reason =
          cause instanceof Error && !(cause instanceof TypeError)
            ? cause.message
            : 'Request failed.'
        rejected.push(`${node.name} / ${stack.name}: ${reason}`)
      }
    }
    notification(
      rejected.length ? 'error' : skippedCount ? 'warning' : 'success',
      `Bulk ${action}: ${submitted} submitted, ${skippedCount} skipped, ${rejected.length} rejected`,
      rejected.join(' '),
    )
  } finally {
    submitting.value = false
  }
}

const selected = (node: string, stack: string) =>
  route.params.node === node && route.params.stack === stack
</script>

<template>
  <nav aria-label="Compose stacks" class="flex min-h-0 flex-col">
    <div
      v-if="!compact && nodes.length"
      class="flex shrink-0 items-center justify-between gap-1 border-b border-default px-2 py-2"
    >
      <UCheckbox
        size="sm"
        label="Select shown"
        :model-value="allChecked"
        :disabled="submitting || 0 === shown.length"
        @update:model-value="selectShown(true === $event)"
      />
      <UDropdownMenu :items="bulkMenu" :content="{ align: 'end' }" :modal="false">
        <UButton
          size="xs"
          color="neutral"
          variant="outline"
          trailing-icon="i-lucide-chevron-down"
          aria-label="Bulk stack actions"
          :disabled="0 === selection.length"
          :loading="submitting"
        >
          Actions{{ selection.length ? ` (${selection.length})` : '' }}
        </UButton>
      </UDropdownMenu>
    </div>
    <DefineStacks v-slot="{ node, select }">
      <div class="space-y-1">
        <UAlert
          v-if="'connected' === node.connection && 0 === node.stacks.length && node.loading"
          color="info"
          variant="soft"
          icon="i-lucide-loader-circle"
          title="Loading stacks..."
          class="p-2"
          :ui="{ title: 'text-xs', icon: 'size-4 animate-spin' }"
        />
        <UAlert
          v-else-if="'connected' === node.connection && 0 === node.stacks.length"
          color="neutral"
          variant="soft"
          :icon="filtering ? 'i-lucide-search-x' : 'i-lucide-layers'"
          :title="filtering ? 'No matching stacks' : 'No stacks'"
          class="mt-2 items-center p-2"
          :ui="{ title: 'text-xs', icon: 'size-4' }"
        />
        <div v-for="stack in node.stacks" :key="stack.name" class="flex min-w-0 items-center">
          <UCheckbox
            v-if="!compact"
            size="sm"
            class="shrink-0 ps-1"
            :aria-label="`Select ${stack.name} on ${node.name}`"
            :model-value="checked.has(stackKey(node.id, stack.name))"
            :disabled="submitting"
            @update:model-value="toggleStack(stackKey(node.id, stack.name), true === $event)"
          />
          <NuxtLink
            :to="`/stacks/${encodeURIComponent(node.id)}/${encodeURIComponent(stack.name)}`"
            :aria-current="selected(node.id, stack.name) ? 'page' : undefined"
            class="group flex min-w-0 flex-1 items-center gap-2 rounded-md px-1.5 py-2 text-sm transition focus-visible:outline-2 focus-visible:outline-primary"
            :class="
              selected(node.id, stack.name)
                ? 'bg-primary/10 font-medium text-primary'
                : 'text-default hover:bg-elevated/70'
            "
            @click="select"
          >
            <span class="relative shrink-0" :class="stack.indicator.color">
              <KadoPose
                :pose="stack.indicator.pose"
                face
                class="size-5 [--kado-success:currentColor]"
                :class="{
                  'motion-safe:animate-pulse': 'updating' === stack.indicator.pose,
                  grayscale: 'offline' === stack.indicator.pose,
                }"
              />
              <span
                class="absolute -right-0.5 bottom-0 size-1.5 rounded-full bg-current ring-1 ring-default"
              />
            </span>
            <span class="min-w-0 flex-1 truncate">{{ stack.name }}</span>
            <UTooltip
              v-if="autoUpdateCount(stack)"
              :text="`${autoUpdateCount(stack)} of ${stack.services.length} containers auto-update`"
            >
              <span class="inline-flex shrink-0 text-primary" tabindex="0">
                <UIcon name="i-lucide-bot" class="size-3.5" />
                <span class="sr-only">Auto-updates</span>
              </span>
            </UTooltip>
            <UTooltip v-if="hasImageUpdates(stack)" text="Updates available">
              <span class="inline-flex shrink-0 text-warning">
                <UIcon name="i-lucide-circle-arrow-up" class="size-3.5" />
                <span class="sr-only">Updates available</span>
              </span>
            </UTooltip>
            <span class="text-[10px] text-muted">{{ stack.indicator.label }}</span>
          </NuxtLink>
        </div>
      </div>
    </DefineStacks>
    <div class="min-h-0 flex-1 space-y-1.5 overflow-y-auto p-2">
      <UAlert
        v-if="workspaceLoading && 0 === nodes.length"
        color="info"
        variant="soft"
        icon="i-lucide-loader-circle"
        title="Loading stacks..."
        class="p-2"
        :ui="{ title: compact ? 'sr-only' : 'text-xs', icon: 'size-4 animate-spin' }"
      />
      <UAlert
        v-else-if="0 === nodes.length"
        color="neutral"
        variant="soft"
        icon="i-lucide-server-off"
        title="No nodes added."
        class="p-2"
        :ui="{ title: compact ? 'sr-only' : 'text-xs', icon: 'size-4' }"
      />
      <section v-for="node in filteredNodes" :key="node.id" class="space-y-1">
        <UPopover
          v-if="compact"
          :content="{ side: 'right', align: 'start' }"
          :ui="{ content: 'w-72 max-w-[calc(100vw-2rem)] p-2' }"
        >
          <UTooltip :text="`${node.name}: ${node.indicator.label}`">
            <UButton
              :aria-label="`${node.name}: ${node.indicator.label}`"
              color="neutral"
              :variant="route.params.node === node.id ? 'soft' : 'ghost'"
              class="relative w-full justify-center p-0"
            >
              <KadoPose
                :pose="node.indicator.pose"
                class="node-drone"
                :class="node.indicator.color"
              />
              <span
                v-if="0 < node.updateCount"
                class="absolute top-1 right-1 size-2 rounded-full bg-warning"
              >
                <span class="sr-only">{{ node.updateCount }} stacks with updates</span>
              </span>
            </UButton>
          </UTooltip>
          <template #content="{ close }">
            <p class="truncate px-2 py-2 text-xs font-semibold text-highlighted">
              {{ node.name }}: {{ node.indicator.label }}
            </p>
            <div class="max-h-80 overflow-y-auto">
              <ReuseStacks
                :node="node"
                :select="
                  () => {
                    close()
                    emit('selected')
                  }
                "
              />
            </div>
          </template>
        </UPopover>
        <template v-else>
          <button
            type="button"
            class="flex w-full min-w-0 items-center gap-2 overflow-hidden rounded-md ps-0.5 pe-2 py-0.5 text-start text-sm font-medium transition-colors hover:bg-elevated/60 focus-visible:outline-2 focus-visible:outline-primary"
            :class="route.params.node === node.id ? 'text-primary' : 'text-default'"
            :aria-label="`${collapsed[node.id] ? 'Expand' : 'Collapse'} stacks on ${node.name}, ${node.indicator.label}${0 < node.updateCount ? `, ${node.updateCount} with updates` : ''}`"
            :aria-expanded="!collapsed[node.id]"
            @click="collapsed[node.id] = !collapsed[node.id]"
          >
            <UTooltip :text="node.indicator.label">
              <KadoPose
                :pose="node.indicator.pose"
                class="node-drone"
                :class="node.indicator.color"
              />
            </UTooltip>
            <span class="min-w-0 flex-1">
              <span class="block truncate">{{ node.name }}</span>
              <span
                v-if="'connected' !== node.connection"
                class="block truncate text-xs"
                :class="node.indicator.color"
                >{{ node.indicator.label }}</span
              >
            </span>
            <UTooltip
              v-if="0 < node.updateCount"
              :text="`${node.updateCount} ${1 === node.updateCount ? 'stack' : 'stacks'} with updates`"
            >
              <UBadge
                color="warning"
                variant="soft"
                size="sm"
                icon="i-lucide-circle-arrow-up"
                class="shrink-0 tabular-nums"
                >{{ node.updateCount }}</UBadge
              >
            </UTooltip>
            <UBadge
              color="neutral"
              variant="soft"
              size="sm"
              icon="i-lucide-layers"
              class="shrink-0 tabular-nums"
            >
              {{ node.stacks.length }}
            </UBadge>
            <UIcon
              v-if="node.loading"
              name="i-lucide-loader-circle"
              class="size-3 shrink-0 animate-spin text-muted"
            />
            <UIcon
              :name="collapsed[node.id] ? 'i-lucide-chevron-right' : 'i-lucide-chevron-down'"
              class="size-4 shrink-0 text-muted"
            />
          </button>
          <div v-show="!collapsed[node.id]" class="ms-4 border-s border-default ps-2">
            <ReuseStacks :node="node" :select="() => emit('selected')" />
          </div>
        </template>
      </section>
    </div>
  </nav>
</template>

<style scoped>
.node-drone {
  width: 2.5rem;
  height: 2.5rem;
  --kado-secondary: currentColor;
  --kado-success: currentColor;
}
</style>
