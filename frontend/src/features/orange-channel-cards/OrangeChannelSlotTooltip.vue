<template>
  <Teleport to="body">
    <div
      ref="panel"
      role="tooltip"
      class="slot-tooltip pointer-events-none fixed z-[120] w-64 rounded-xl border border-gray-200 bg-white p-3 text-xs leading-5 text-gray-600 shadow-lg dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300"
    >
      <div class="flex items-start justify-between gap-2">
        <strong class="min-w-0 break-words text-[13px] text-gray-900 dark:text-white">{{ name }}</strong>
        <span class="shrink-0 rounded-full px-2 text-[11px] font-semibold" :class="badge">{{ status }}</span>
      </div>
      <div class="mt-0.5 tabular-nums text-gray-500 dark:text-gray-400">{{ range }}</div>
      <div class="mt-2 border-t border-gray-100 pt-2 dark:border-dark-700">
        <slot v-if="!interval" />
        <dl v-else-if="metrics" class="grid grid-cols-[1fr_auto] gap-x-3 gap-y-0.5">
          <dt>{{ t('orangeChannelCards.successRate') }}</dt><dd>{{ metrics.success }}</dd>
          <dt>{{ t('orangeChannelCards.cacheRate') }}</dt><dd>{{ metrics.cache }}</dd>
          <dt>{{ t('orangeChannelCards.averageTtft') }}</dt><dd>{{ metrics.ttft }}</dd>
        </dl>
        <span v-else>{{ t(interval.state === 'no-traffic' ? 'orangeChannelCards.noTrafficHint' : 'orangeChannelCards.coverageHint') }}</span>
      </div>
      <i aria-hidden="true" class="absolute h-2.5 w-2.5 border-b border-r" />
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onMounted, onUpdated, ref } from 'vue'
import { useEventListener } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { metricsFor, type OrangeTimelineSlot } from './orangeChannelCardsFormat'

const props = defineProps<{
  anchor: HTMLElement
  interval?: OrangeTimelineSlot
  badgeClass?: string
  name: string
  status: string
  range: string
}>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const panel = ref<HTMLElement>()
const metrics = computed(() => props.interval?.bucket && metricsFor(props.interval.bucket))
const badge = computed(() => {
  if (props.badgeClass) return props.badgeClass
  switch (props.interval?.bucket?.health.overall) {
    case 'healthy': return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
    case 'warning': return 'bg-amber-50 text-amber-700 dark:bg-amber-900/30 dark:text-amber-300'
    case 'critical': return 'bg-red-50 text-red-700 dark:bg-red-900/30 dark:text-red-300'
    default: return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
  }
})

function position() {
  const box = panel.value!
  const rect = props.anchor.getBoundingClientRect()
  const center = rect.left + rect.width / 2
  const margin = 12
  const gap = 8
  const left = Math.max(margin, Math.min(center - box.offsetWidth / 2, window.innerWidth - margin - box.offsetWidth))
  const above = rect.top - gap - box.offsetHeight
  const below = above < margin && window.innerHeight - rect.bottom > rect.top
  const top = below ? rect.bottom + gap : above
  box.style.left = left + 'px'
  box.style.top = Math.max(margin, Math.min(top, window.innerHeight - margin - box.offsetHeight)) + 'px'
  box.style.setProperty('--arrow', Math.max(12, Math.min(center - left, box.offsetWidth - 12)) + 'px')
  box.dataset.side = below ? 'bottom' : 'top'
}

onMounted(position)
onUpdated(position)
useEventListener(window, 'pointerdown', event => {
  if (!props.anchor.contains(event.target as Node)) emit('close')
}, true)
useEventListener(window, 'keydown', event => {
  if (event.key !== 'Escape') return
  event.stopImmediatePropagation()
  emit('close')
}, true)
useEventListener(window, 'scroll', () => emit('close'), true)
useEventListener(window, 'resize', () => emit('close'))
useEventListener(window, 'blur', () => emit('close'))
</script>

<style scoped>
.slot-tooltip { max-width: calc(100vw - 24px); }
.slot-tooltip strong { overflow-wrap: anywhere; }
.slot-tooltip dd { @apply text-right font-semibold tabular-nums text-gray-900 dark:text-white; }
.slot-tooltip i {
  left: var(--arrow);
  bottom: -1px;
  background: inherit;
  border-color: inherit;
  transform: translate(-50%, 50%) rotate(45deg);
}
.slot-tooltip[data-side="bottom"] i {
  top: -1px;
  bottom: auto;
  transform: translate(-50%, -50%) rotate(225deg);
}
@media (prefers-reduced-motion: no-preference) {
  .slot-tooltip { animation: appear 120ms ease-out; }
  @keyframes appear { from { opacity: 0; transform: translateY(3px); } }
}
</style>
