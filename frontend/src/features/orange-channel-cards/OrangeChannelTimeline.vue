<template>
  <section class="mt-3">
    <div class="mb-2 flex items-center justify-between gap-2 text-xs text-gray-500 dark:text-gray-400">
      <span>{{ t('orangeChannelCards.recentCalls', { window: windowLabel }) }}</span>
    </div>
    <div class="grid grid-flow-col auto-cols-fr" :class="slots.length > 18 ? 'gap-0.5' : 'gap-1'" role="group" :aria-label="t('orangeChannelCards.timelineLabel', { group: name, window: windowLabel })">
      <button
        v-for="(slot, index) in slots"
        :key="slot.start"
        type="button"
        class="orange-status-color timeline-slot relative h-6 border-y-[6px] border-transparent bg-clip-padding min-w-0 rounded-sm transition hover:scale-y-125 focus-visible:z-10 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-primary-500"
        :class="slot.healthClass"
        :aria-pressed="selected?.start === slot.start"
        :aria-label="labels[index]"
        @pointerenter="enter($event, slot)"
        @pointerleave="leave"
        @focus="open($event, slot)"
        @blur="blur"
        @click="click($event, slot)"
      />
    </div>
    <div class="mt-1 flex justify-between text-[10px] text-gray-400">
      <span>{{ axisLabel(slots[0]?.start) }}</span>
      <span>{{ axisLabel(slots[slots.length / 2]?.start) }}</span>
      <span>{{ axisLabel(slots[slots.length - 1]?.end) }}</span>
    </div>
    <OrangeChannelSlotTooltip
      v-if="current && selected"
      :anchor="current.anchor"
      :interval="selected"
      :name="name"
      :status="slotStatus(selected)"
      :range="slotRange(selected)"
      @close="close"
    />
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorCoverage, MonitorMatrixRow } from '@/api/channelMonitorV2'
import { buildOrangeTimeline, metricsFor, type OrangeTimelineSlot } from './orangeChannelCardsFormat'
import OrangeChannelSlotTooltip from './OrangeChannelSlotTooltip.vue'
import { useOrangeTimelineTooltip } from './useOrangeTimelineTooltip'
import { channelRange } from './orangeChannelRanges'

const props = defineProps<{ row: MonitorMatrixRow; coverage: MonitorCoverage }>()
const { t, locale } = useI18n()
const range = computed(() => channelRange(props.coverage.bucket_seconds).range)
const windowLabel = computed(() => t('orangeChannelCards.windows.' + range.value))
const slots = computed(() => buildOrangeTimeline(props.row, props.coverage))
const { current, selected, enter, leave, open, click, blur, close } = useOrangeTimelineTooltip(slots)
const name = computed(() => props.row.model === '__other__' ? t('channelMonitorV2.otherModels')
  : props.row.model || props.row.group_name || t('orangeChannelCards.unnamedGroup'))
const time = computed(() => new Intl.DateTimeFormat(locale.value, { hour: '2-digit', minute: '2-digit' }))
const date = computed(() => new Intl.DateTimeFormat(locale.value, { month: '2-digit', day: '2-digit' }))
const labels = computed(() => slots.value.map(slotLabel))

function axisLabel(value?: string) {
  if (!value || range.value === '90m') return timeLabel(value)
  const day = date.value.format(new Date(value))
  return range.value === '30d' ? day : day + ' ' + timeLabel(value)
}

function timeLabel(value?: string) {
  return value ? time.value.format(new Date(value)) : '—'
}

function slotRange(slot: OrangeTimelineSlot) {
  const from = date.value.format(new Date(slot.start))
  const to = date.value.format(new Date(slot.end))
  return from + ' ' + timeLabel(slot.start) + ' – ' + (from === to ? '' : to + ' ') + timeLabel(slot.end)
}

function slotStatus(slot: OrangeTimelineSlot) {
  const state = slot.bucket?.health.overall ?? (slot.state === 'coverage' ? 'coverage' : 'noTraffic')
  return t('orangeChannelCards.' + state)
}

function slotLabel(slot: OrangeTimelineSlot): string {
  const details = [slotRange(slot), slotStatus(slot)]
  if (!slot.bucket) return details.join(' · ')
  const values = metricsFor(slot.bucket)
  details.push(
    t('orangeChannelCards.successRate') + ' ' + values.success,
    t('orangeChannelCards.cacheRate') + ' ' + values.cache,
    t('orangeChannelCards.averageTtft') + ' ' + values.ttft,
  )
  return details.join(' · ')
}
</script>

<style scoped>
.timeline-slot[aria-pressed="true"] { transform: scaleY(1.3); }
</style>

<style>
.orange-status-color.health-healthy { background-color: #22b879; }
.orange-status-color.health-warning { background-color: #e9a52f; }
.orange-status-color.health-critical { background-color: #e96366; }
.orange-status-color.health-unknown { background-color: #8695b3; }
.orange-status-color.health-idle { background-color: #cbd5e1; }
.orange-status-color.health-pending { background-image: repeating-linear-gradient(120deg,#a1a1aa 0 2px,#e4e4e7 2px 4px); }
</style>
