<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { storeToRefs } from 'pinia'
import { useLocalStorage } from '@vueuse/core'
import { useHead } from '#app'
import { definePageMeta } from '#imports'
import { NuxtLink } from '#components'
import UAlert from '@nuxt/ui/components/Alert.vue'
import UBadge from '@nuxt/ui/components/Badge.vue'
import UButton from '@nuxt/ui/components/Button.vue'
import UIcon from '@nuxt/ui/components/Icon.vue'
import UTooltip from '@nuxt/ui/components/Tooltip.vue'
import ClearLogsButton from '~/components/ClearLogsButton.vue'
import StatCard from '~/components/StatCard.vue'
import NodeResources from '~/components/NodeResources.vue'
import { useDialog } from '~/composables/useDialog'
import { useLogs } from '~/composables/useLogs'
import { useWorkspaceStore } from '~/store/workspace'
import type { LogEntry, StatCardProps, WorkspaceNode, WorkspaceStack } from '~/types'
import { containerProblem, imageUpdateTooltip } from '~/utils/stacks'
import { formatLogDate, getLogLevel, logNodeLabel } from '~/utils/logs'
import { notification } from '~/utils'

definePageMeta({ layout: 'workspace' })

const workspace = useWorkspaceStore()
const { nodes, loading: workspaceLoading } = storeToRefs(workspace)
const compact = useLocalStorage('overview_compact', false)
const sectionSpacing = computed(() => (compact.value ? 'space-y-3' : 'space-y-6'))
const rowPadding = computed(() => (compact.value ? 'py-2' : 'py-3'))
const { confirmDialog } = useDialog()
const {
  entries: logEntries,
  error: logsError,
  truncated: logsTruncated,
  start: startLogs,
  refresh: refreshLogs,
} = useLogs({ summary: true })
const recentLogs = computed(() => logEntries.value.toReversed())
const logsLink = (entry?: LogEntry) => ({
  path: '/logs',
  query: {
    levels: 'info,warning,error',
    ...('string' === typeof entry?.fields.node_id ? { node: entry.fields.node_id } : {}),
  },
})
onMounted(() => {
  void startLogs()
})

const enabledNodes = computed(() => nodes.value.filter((node) => !node.paused))
const updateLimit = ref(5)
const recentUpdates = computed(() =>
  enabledNodes.value
    .flatMap((node) => (node.updates ?? []).map((update) => ({ node, update })))
    .sort((a, b) => Date.parse(b.update.updated_at) - Date.parse(a.update.updated_at)),
)
const shortImageId = (id: string) => id.replace(/^sha256:/, '').slice(0, 12)
const reportingNodes = computed(() =>
  enabledNodes.value.filter((node) => 'connected' === node.connection),
)
const unavailableNodes = computed(() =>
  enabledNodes.value.filter(
    (node) => 'unavailable' === node.connection || 'reconnecting' === node.connection,
  ),
)
const currentStacks = computed(() =>
  enabledNodes.value.flatMap((node) =>
    node.stacks
      .filter(
        (stack) =>
          !stack.loading || 'unknown' !== stack.status || !!stack.services.length || !!stack.error,
      )
      .map((stack) => ({
        node,
        stack,
        verified: 'connected' === node.connection && !stack.loading,
      })),
  ),
)
const issues = computed(() =>
  currentStacks.value
    .flatMap(({ node, stack, verified }) => {
      const messages = stack.error
        ? [stack.error]
        : stack.services.flatMap((service) => {
            const problem = containerProblem(service)
            const check = service.image_update
            return [
              ...(problem ? [`${service.name}: ${problem}`] : []),
              ...('error' === check?.status ? [`${service.name}: update check failed`] : []),
            ]
          })
      const priority = stack.error
        ? 0
        : stack.services.some((service) => containerProblem(service))
          ? 1
          : 2
      return messages.length ? [{ node, stack, messages, priority, verified }] : []
    })
    .sort(
      (a, b) =>
        a.priority - b.priority ||
        a.node.name.localeCompare(b.node.name) ||
        a.stack.name.localeCompare(b.stack.name),
    ),
)
const busyStacks = computed(() =>
  currentStacks.value.filter(({ stack, verified }) => verified && stack.busy),
)
const updates = computed(() =>
  currentStacks.value.flatMap(({ node, stack, verified }) => {
    if (stack.error) {
      return []
    }
    const updating = verified && false === stack.updateSort?.finished
    const services = updating
      ? []
      : stack.services.filter((service) => {
          const status = service.image_update?.status
          return (
            'available' === status || 'error' === status || ('checking' === status && !stack.busy)
          )
        })
    if (!updating && !services.length) {
      return []
    }

    const available = services.some((service) => 'available' === service.image_update?.status)
    const checking =
      verified && !updating && !stack.busy && workspace.isCheckingImages(node.id, stack.name)
    const actionLabel = updating
      ? 'Updating…'
      : available
        ? 'Update stack'
        : checking
          ? 'Checking…'
          : 'Retry check'
    const actionDisabled =
      !verified ||
      updating ||
      !!stack.busy ||
      workspace.isSubmitting(node.id, stack.name) ||
      (!available && checking)
    return [
      {
        node,
        stack,
        services,
        verified,
        available,
        updating,
        checking,
        actionLabel,
        actionDisabled,
      },
    ]
  }),
)
const availableUpdates = computed(
  () => updates.value.filter((item) => item.verified && item.available).length,
)
const updateStack = async (node: WorkspaceNode, stack: WorkspaceStack) => {
  const { status } = await confirmDialog({
    title: 'Update stack?',
    message: `Update ${stack.name} on ${node.name}? This can restart containers in the stack.`,
    confirmText: 'Update stack',
  })
  if (
    !status ||
    !updates.value.some(
      (item) =>
        node.id === item.node.id &&
        stack.name === item.stack.name &&
        item.available &&
        !item.actionDisabled,
    )
  ) {
    return
  }
  try {
    await workspace.runAction(node.id, stack.name, 'update')
  } catch (cause) {
    notification(
      'error',
      'Update stack',
      `Could not update ${stack.name} on ${node.name}. ${cause instanceof Error ? cause.message : ''}`,
    )
  }
}
const counts = computed<Array<StatCardProps & { href: string }>>(() => [
  {
    label: 'Nodes',
    value: `${reportingNodes.value.length} / ${nodes.value.length}`,
    tooltip: `${unavailableNodes.value.length} offline, ${nodes.value.length - enabledNodes.value.length} paused`,
    icon: 'i-lucide-server',
    href: '#resources-heading',
  },
  {
    label: 'Attention',
    value: issues.value.filter((item) => item.verified).length,
    icon: 'i-lucide-triangle-alert',
    href:
      unavailableNodes.value.length || issues.value.length
        ? '#attention-heading'
        : '#resources-heading',
  },
  {
    label: 'Updates',
    value: availableUpdates.value,
    icon: 'i-lucide-circle-arrow-up',
    href: updates.value.length ? '#updates-heading' : '#resources-heading',
  },
  {
    label: 'Busy',
    value: busyStacks.value.length,
    icon: 'i-lucide-loader-circle',
    href: busyStacks.value.length ? '#busy-heading' : '#resources-heading',
  },
])

const checkUpdates = async () => {
  const { status } = await confirmDialog({
    title: 'Check for updates?',
    message: 'Check all configured nodes for container image updates?',
    confirmText: 'Check for updates',
  })
  if (status) {
    await workspace.checkImages()
  }
}

const refreshing = ref(false)
const refreshOverview = async () => {
  if (refreshing.value) {
    return
  }
  refreshing.value = true
  try {
    await workspace.load()
    const failures = await workspace.refreshNodeInfo()
    if (0 < failures.length) {
      notification(
        'error',
        'Refresh',
        `Could not refresh node resource usage. ${failures.join(' ')}`,
      )
    }
  } finally {
    refreshing.value = false
  }
}

const draggedNode = ref('')
const dropTarget = ref('')
const startDrag = (event: PointerEvent, id: string) => {
  if (
    0 !== event.button ||
    workspace.savingNodeOrder ||
    !(event.currentTarget instanceof HTMLElement)
  ) {
    return
  }
  event.currentTarget.setPointerCapture(event.pointerId)
  draggedNode.value = id
}
const dragNode = (event: PointerEvent) => {
  if (!draggedNode.value) {
    return
  }
  const target = document
    .elementFromPoint(event.clientX, event.clientY)
    ?.closest<HTMLElement>('[data-node-id]')
  dropTarget.value = target?.dataset.nodeId ?? ''
}
const endDrag = () => {
  draggedNode.value = ''
  dropTarget.value = ''
}
const dropNode = () => {
  const id = draggedNode.value
  const target = dropTarget.value
  endDrag()
  if (id && target) {
    void workspace.moveNode(id, target)
  }
}
const moveByKeyboard = async (event: KeyboardEvent, id: string, direction: number) => {
  const index = nodes.value.findIndex((node) => id === node.id)
  const target = nodes.value[index + direction]
  if (target && event.currentTarget instanceof HTMLElement) {
    const handle = event.currentTarget
    await workspace.moveNode(id, target.id)
    await nextTick()
    handle.focus()
  }
}

useHead({ title: 'Overview' })
</script>

<template>
  <div class="min-w-0" :class="sectionSpacing">
    <div class="flex flex-wrap items-center justify-end gap-2">
      <UButton
        :color="compact ? 'primary' : 'neutral'"
        :variant="compact ? 'soft' : 'outline'"
        icon="i-lucide-list"
        :aria-pressed="compact"
        @click="compact = !compact"
        >Compact view</UButton
      >
      <UButton
        color="neutral"
        variant="outline"
        icon="i-lucide-refresh-cw"
        aria-label="Check for updates on all nodes"
        :loading="workspace.isCheckingImages()"
        :disabled="workspace.isCheckingImages() || !reportingNodes.length"
        @click="checkUpdates"
        >Check for updates</UButton
      >
      <UButton
        color="neutral"
        variant="outline"
        icon="i-lucide-refresh-cw"
        :loading="workspaceLoading || refreshing"
        @click="refreshOverview"
        >Refresh</UButton
      >
    </div>

    <div class="grid sm:grid-cols-2 xl:grid-cols-4" :class="compact ? 'gap-2' : 'gap-4'">
      <a
        v-for="count in counts"
        :key="count.href + count.icon"
        :href="count.href"
        class="min-w-0 rounded-lg focus-visible:outline-2 focus-visible:outline-primary"
      >
        <StatCard
          :label="count.label"
          :value="count.value"
          :icon="count.icon"
          color="neutral"
          :hint="count.hint"
          :tooltip="count.tooltip"
        />
      </a>
    </div>

    <section
      v-if="unavailableNodes.length || issues.length"
      class="app-card overflow-hidden"
      aria-labelledby="attention-heading"
    >
      <div class="flex items-center gap-2 border-b border-default px-4" :class="rowPadding">
        <UIcon name="i-lucide-triangle-alert" class="size-4 text-warning" />
        <h2 id="attention-heading" class="text-sm font-semibold text-highlighted">
          Needs attention
        </h2>
        <UBadge color="warning" variant="subtle" size="sm">{{
          unavailableNodes.length + issues.length
        }}</UBadge>
      </div>
      <ul class="divide-y divide-default">
        <li v-for="node in unavailableNodes" :key="node.id">
          <NuxtLink
            :to="`/nodes/${encodeURIComponent(node.id)}`"
            class="flex min-w-0 items-start gap-3 px-4 hover:bg-elevated"
            :class="rowPadding"
          >
            <UIcon name="i-lucide-server-off" class="mt-0.5 size-4 shrink-0 text-error" />
            <div class="min-w-0 flex-1 space-y-1">
              <p class="text-sm font-medium text-highlighted">{{ node.name }}</p>
              <p v-if="node.error" class="text-xs text-muted">
                {{ node.error }}
              </p>
              <UTooltip text="Cached stack inventory. Current status is unknown.">
                <UBadge
                  icon="i-lucide-layers"
                  color="neutral"
                  variant="subtle"
                  size="sm"
                  tabindex="0"
                  >{{ node.stacks.length }} unverified</UBadge
                >
              </UTooltip>
            </div>
            <UBadge
              :color="'reconnecting' === node.connection ? 'warning' : 'error'"
              :icon="
                'reconnecting' === node.connection ? 'i-lucide-loader-circle' : 'i-lucide-wifi-off'
              "
              variant="subtle"
              size="sm"
              >{{ 'reconnecting' === node.connection ? 'Reconnecting' : 'Unavailable' }}</UBadge
            >
          </NuxtLink>
        </li>
        <li v-for="item in issues" :key="`${item.node.id}/${item.stack.name}`">
          <NuxtLink
            :to="`/stacks/${encodeURIComponent(item.node.id)}/${encodeURIComponent(item.stack.name)}`"
            class="flex min-w-0 items-start gap-3 px-4 hover:bg-elevated"
            :class="rowPadding"
          >
            <UIcon name="i-lucide-triangle-alert" class="mt-0.5 size-4 shrink-0 text-warning" />
            <div class="min-w-0 flex-1 space-y-1">
              <p class="text-xs text-muted">{{ item.node.name }}</p>
              <p class="text-sm font-medium text-highlighted">{{ item.stack.name }}</p>
              <p
                v-for="message in item.messages"
                :key="message"
                class="whitespace-pre-line wrap-break-word text-xs text-muted"
              >
                {{ message }}
              </p>
            </div>
            <UBadge v-if="!item.verified" color="warning" variant="subtle" size="sm">
              Unverified
            </UBadge>
            <UBadge
              :color="0 === item.priority ? 'error' : 'warning'"
              :icon="0 === item.priority ? 'i-lucide-circle-alert' : 'i-lucide-triangle-alert'"
              variant="subtle"
              size="sm"
              >{{
                0 === item.priority
                  ? 'Unavailable'
                  : 1 === item.priority
                    ? 'Container'
                    : 'Check failed'
              }}</UBadge
            >
          </NuxtLink>
        </li>
      </ul>
    </section>

    <section v-if="busyStacks.length" aria-labelledby="busy-heading" class="space-y-3">
      <h2 id="busy-heading" class="text-sm font-semibold text-highlighted">In progress</h2>
      <div class="flex flex-wrap gap-2">
        <NuxtLink
          v-for="item in busyStacks"
          :key="`${item.node.id}/${item.stack.name}`"
          :to="`/stacks/${encodeURIComponent(item.node.id)}/${encodeURIComponent(item.stack.name)}`"
          class="rounded-md focus-visible:outline-2 focus-visible:outline-primary"
        >
          <UBadge
            color="info"
            variant="subtle"
            icon="i-lucide-loader-circle"
            :ui="{ leadingIcon: 'animate-spin' }"
            >{{ item.node.name }} / {{ item.stack.name }}</UBadge
          >
        </NuxtLink>
      </div>
    </section>

    <div class="min-w-0" :class="sectionSpacing">
      <section class="min-w-0 space-y-3" aria-labelledby="resources-heading">
        <div class="flex items-center justify-between gap-2">
          <h2
            id="resources-heading"
            class="inline-flex items-center gap-2 text-sm font-semibold text-highlighted"
          >
            <UIcon name="i-lucide-chart-no-axes-combined" class="size-4 text-primary" />
            Node resources
          </h2>
        </div>
        <div
          class="grid items-start md:grid-cols-2"
          :class="compact ? 'gap-2 xl:grid-cols-3 2xl:grid-cols-4' : 'gap-4'"
        >
          <NodeResources
            v-for="node in nodes"
            :key="node.id"
            :node="node"
            :compact="compact"
            :data-node-id="node.id"
            :class="{
              'opacity-50': node.id === draggedNode,
              'ring-2 ring-primary': node.id === dropTarget && node.id !== draggedNode,
            }"
          >
            <template #leading>
              <UTooltip
                v-if="1 < nodes.length"
                text="Drag to reorder, or use the up and down arrow keys."
              >
                <button
                  type="button"
                  class="flex size-8 shrink-0 cursor-grab touch-none items-center justify-center rounded-md bg-elevated text-toned hover:text-primary focus-visible:outline-2 focus-visible:outline-primary active:cursor-grabbing disabled:cursor-wait"
                  :aria-label="`Reorder ${node.name}`"
                  :disabled="workspace.savingNodeOrder"
                  @pointerdown="startDrag($event, node.id)"
                  @pointermove="dragNode"
                  @pointerup="dropNode"
                  @pointercancel="endDrag"
                  @keydown.up.prevent="moveByKeyboard($event, node.id, -1)"
                  @keydown.down.prevent="moveByKeyboard($event, node.id, 1)"
                >
                  <UIcon name="i-lucide-grip-vertical" class="size-5" />
                </button>
              </UTooltip>
            </template>
          </NodeResources>
        </div>
      </section>

      <section
        v-if="updates.length"
        class="app-card min-w-0 overflow-hidden"
        aria-labelledby="updates-heading"
      >
        <div
          class="flex flex-wrap items-center justify-between gap-2 border-b border-default px-4"
          :class="rowPadding"
        >
          <h2
            id="updates-heading"
            class="inline-flex items-center gap-2 text-sm font-semibold text-highlighted"
          >
            <UIcon name="i-lucide-package" class="size-4 text-primary" />Updates
          </h2>
        </div>
        <ul class="divide-y divide-default">
          <li
            v-for="item in updates"
            :key="`${item.node.id}/${item.stack.name}`"
            class="px-4"
            :class="[
              rowPadding,
              compact
                ? 'grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1.5 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)_auto]'
                : 'space-y-3',
            ]"
          >
            <div
              :class="compact ? 'contents' : 'flex flex-wrap items-center justify-between gap-2'"
            >
              <NuxtLink
                :to="`/stacks/${encodeURIComponent(item.node.id)}/${encodeURIComponent(item.stack.name)}`"
                class="min-w-0 wrap-anywhere text-sm font-medium text-highlighted hover:text-primary"
                >{{ item.node.name }} / {{ item.stack.name }}</NuxtLink
              >
              <UButton
                size="xs"
                :color="item.available || item.updating ? 'primary' : 'neutral'"
                :variant="item.available || item.updating ? 'soft' : 'outline'"
                :icon="
                  item.available || item.updating
                    ? 'i-lucide-cloud-download'
                    : 'i-lucide-refresh-cw'
                "
                :class="compact ? 'col-start-2 row-start-1 sm:col-start-3' : ''"
                :label="item.actionLabel"
                :loading="item.updating || (!item.available && item.checking)"
                :disabled="item.actionDisabled"
                :aria-label="`${item.actionLabel}: ${item.node.name} / ${item.stack.name}`"
                @click="
                  item.available
                    ? updateStack(item.node, item.stack)
                    : workspace.checkImages(item.node.id, item.stack.name)
                "
              />
            </div>
            <div
              v-if="item.services.length || !item.verified"
              :class="
                compact
                  ? 'col-span-2 col-start-1 row-start-2 flex min-w-0 flex-wrap items-center gap-1.5 sm:col-span-1 sm:col-start-2 sm:row-start-1'
                  : 'space-y-3'
              "
            >
              <UBadge v-if="!item.verified" color="warning" variant="subtle">Unverified</UBadge>
              <div
                v-for="service in item.services"
                :key="service.name"
                :class="compact ? 'max-w-full min-w-0' : 'space-y-1'"
              >
                <div class="flex flex-wrap items-center gap-2">
                  <span v-if="!compact" class="break-all text-xs font-medium">
                    {{ service.service }}
                  </span>
                  <UTooltip
                    v-if="service.image_update"
                    :text="
                      compact
                        ? `${service.image}\n${imageUpdateTooltip(service.image_update)}`
                        : imageUpdateTooltip(service.image_update)
                    "
                    :ui="
                      compact
                        ? {
                            content: 'h-auto max-w-[min(24rem,90vw)]',
                            text: 'wrap-anywhere whitespace-pre-line',
                          }
                        : { text: 'whitespace-pre-line' }
                    "
                  >
                    <UBadge
                      :icon="
                        'available' === service.image_update.status
                          ? 'i-lucide-package'
                          : 'error' === service.image_update.status
                            ? 'i-lucide-circle-alert'
                            : 'i-lucide-loader-circle'
                      "
                      size="sm"
                      variant="subtle"
                      :color="
                        'available' === service.image_update.status
                          ? 'warning'
                          : 'error' === service.image_update.status
                            ? 'error'
                            : 'info'
                      "
                      :class="compact ? 'max-w-full wrap-anywhere' : ''"
                      tabindex="0"
                      >{{ compact ? `${service.service}: ` : ''
                      }}{{
                        'available' === service.image_update.status
                          ? 'Update'
                          : 'error' === service.image_update.status
                            ? 'Failed'
                            : 'Checking'
                      }}</UBadge
                    >
                  </UTooltip>
                </div>
                <p v-if="!compact" class="break-all font-mono text-xs text-muted">
                  {{ service.image }}
                </p>
                <UTooltip
                  v-if="!compact && service.image_update?.checked_at"
                  :text="formatLogDate(service.image_update.checked_at, 'timestamp')"
                >
                  <span class="inline-flex items-center gap-1 text-xs text-muted" tabindex="0"
                    ><UIcon name="i-lucide-clock" class="size-3" /><time
                      :datetime="service.image_update.checked_at"
                      >{{ formatLogDate(service.image_update.checked_at, 'clock') }}</time
                    ></span
                  >
                </UTooltip>
              </div>
            </div>
          </li>
        </ul>
      </section>
    </div>

    <section
      v-if="recentUpdates.length"
      class="app-card overflow-hidden"
      aria-labelledby="recent-updates-heading"
    >
      <div class="flex items-center gap-2 border-b border-default px-4" :class="rowPadding">
        <UIcon name="i-lucide-history" class="size-4 text-primary" />
        <h2 id="recent-updates-heading" class="text-sm font-semibold text-highlighted">
          Recent updates
        </h2>
      </div>
      <ul class="divide-y divide-default">
        <li
          v-for="{ node, update } in recentUpdates.slice(0, updateLimit)"
          :key="`${node.id}/${update.stack}/${update.service}/${update.updated_at}`"
          class="grid grid-cols-[minmax(0,1fr)_auto] items-start gap-x-3 gap-y-1 px-4 sm:grid-cols-[auto_minmax(0,1fr)_auto]"
          :class="rowPadding"
        >
          <time
            :datetime="update.updated_at"
            class="col-span-2 text-xs text-muted tabular-nums sm:col-span-1 sm:pt-1"
            >{{ formatLogDate(update.updated_at, 'detail') }}</time
          >
          <div class="min-w-0 space-y-1 wrap-anywhere">
            <NuxtLink
              :to="`/stacks/${encodeURIComponent(node.id)}/${encodeURIComponent(update.stack)}`"
              class="text-sm font-medium text-highlighted hover:text-primary"
              >{{ [node.name, update.stack, update.service].filter(Boolean).join(' / ') }}</NuxtLink
            >
            <div
              v-if="update.image || update.previous_image_id || update.new_image_id"
              class="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted"
            >
              <span v-if="update.image" class="font-mono">{{ update.image }}</span>
              <span v-if="update.previous_image_id || update.new_image_id">
                Image ID
                <code v-if="update.previous_image_id">{{
                  shortImageId(update.previous_image_id)
                }}</code>
                <span v-if="update.previous_image_id && update.new_image_id"> → </span>
                <code v-if="update.new_image_id">{{ shortImageId(update.new_image_id) }}</code>
              </span>
            </div>
            <p v-if="update.error" class="text-xs text-error">{{ update.error }}</p>
          </div>
          <div class="flex flex-col items-end gap-1 sm:flex-row sm:items-center sm:gap-2">
            <span class="text-xs text-muted" :data-update-source="update.source ?? 'automatic'">
              {{ 'manual' === update.source ? 'Manual' : 'Automatic' }}
            </span>
            <UBadge
              size="sm"
              variant="subtle"
              :color="'success' === update.result ? 'success' : 'error'"
              :icon="
                'success' === update.result ? 'i-lucide-circle-check' : 'i-lucide-circle-alert'
              "
              >{{ 'success' === update.result ? 'Updated' : 'Failed' }}</UBadge
            >
          </div>
        </li>
      </ul>
      <div
        v-if="5 < recentUpdates.length"
        class="flex justify-center gap-2 border-t border-default p-2"
      >
        <UButton
          v-if="updateLimit < recentUpdates.length"
          color="neutral"
          variant="ghost"
          size="xs"
          icon="i-lucide-chevron-down"
          @click="updateLimit += 10"
          >Show more</UButton
        >
        <UButton
          v-if="5 < updateLimit"
          color="neutral"
          variant="ghost"
          size="xs"
          icon="i-lucide-chevron-up"
          @click="updateLimit = 5"
          >Show less</UButton
        >
      </div>
    </section>

    <section
      v-if="recentLogs.length || logsError"
      class="app-card overflow-hidden"
      aria-labelledby="recent-errors-heading"
    >
      <div
        class="flex flex-wrap items-center justify-between gap-2 border-b border-default px-4"
        :class="rowPadding"
      >
        <h2
          id="recent-errors-heading"
          class="inline-flex items-center gap-2 text-sm font-semibold text-highlighted"
        >
          <UIcon name="i-lucide-scroll-text" class="size-4 text-warning" />
          <NuxtLink :to="logsLink()" class="hover:text-primary">Recent logs</NuxtLink>
        </h2>
        <ClearLogsButton @cleared="refreshLogs" />
      </div>
      <UAlert v-if="logsError" color="warning" :title="logsError" class="m-3">
        <template #actions
          ><UButton size="xs" color="neutral" variant="outline" @click="refreshLogs"
            >Retry</UButton
          ></template
        >
      </UAlert>
      <ul v-if="recentLogs.length" class="divide-y divide-default">
        <li v-for="entry in recentLogs" :key="entry.id" :data-log-id="entry.id">
          <NuxtLink
            :to="logsLink(entry)"
            class="block px-4 hover:bg-elevated"
            :class="[rowPadding, compact ? 'space-y-1' : 'space-y-2']"
          >
            <div class="flex flex-wrap items-center gap-2 text-xs text-muted">
              <UBadge
                :icon="
                  'info' === getLogLevel(entry.level)
                    ? 'i-lucide-circle-check'
                    : 'error' === getLogLevel(entry.level)
                      ? 'i-lucide-circle-alert'
                      : 'i-lucide-triangle-alert'
                "
                size="sm"
                variant="subtle"
                :color="
                  'info' === getLogLevel(entry.level)
                    ? 'success'
                    : 'error' === getLogLevel(entry.level)
                      ? 'error'
                      : 'warning'
                "
                >{{ 'info' === getLogLevel(entry.level) ? 'Updated' : entry.level }}</UBadge
              >
              <UBadge icon="i-lucide-server" color="neutral" variant="subtle" size="sm">{{
                logNodeLabel(entry)
              }}</UBadge>
              <UTooltip :text="formatLogDate(entry.timestamp, 'timestamp')"
                ><time :datetime="entry.timestamp" tabindex="0">{{
                  formatLogDate(entry.timestamp, 'clock')
                }}</time></UTooltip
              >
            </div>
            <p class="whitespace-pre-wrap wrap-break-word text-sm">{{ entry.message }}</p>
          </NuxtLink>
        </li>
      </ul>
      <div v-if="logsTruncated" class="border-t border-default px-4 py-2">
        <UTooltip text="Older application logs have expired. Stack command output is live-only."
          ><UBadge icon="i-lucide-history" color="neutral" variant="subtle" size="sm" tabindex="0"
            >Limited history</UBadge
          ></UTooltip
        >
      </div>
    </section>
  </div>
</template>
