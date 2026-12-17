<template>
  <section class="mt-3">
    <div class="mb-2 flex items-center justify-between gap-2 text-xs text-gray-500 dark:text-gray-400">
      <span>{{ t('orangeChannelCards.recentCalls') }}</span>
    </div>
    <div class="grid grid-cols-[repeat(18,minmax(0,1fr))] gap-1" role="group" :aria-label="t('orangeChannelCards.timelineLabel', { group: row.group_name || row.group_id })">
      <button
        v-for="slot in slots"
        :key="slot.start"
        type="button"
        class="orange-status-color timeline-slot relative h-6 border-y-[6px] border-transparent bg-clip-padding min-w-0 rounded-sm transition hover:scale-y-125 focus-visible:z-10 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-primary-500"
        :class="slot.healthClass"
        :aria-pressed="selected?.start === slot.start"
        :aria-label="slotLabel(slot)"
        @mouseenter="selected = slot"
        @focus="selected = slot"
        @click="selected = slot"
      />
    </div>
    <div class="mt-1 flex justify-between text-[10px] text-gray-400">
      <span>{{ timeLabel(slots[0]?.start) }}</span>
      <span>{{ timeLabel(slots[9]?.start) }}</span>
      <span>{{ timeLabel(slots[17]?.end) }}</span>
    </div>
    <div class="mt-2 min-h-9 rounded-lg bg-gray-50 px-3 py-2 text-xs text-gray-600 dark:bg-dark-900/50 dark:text-gray-300" aria-live="polite">
      <template v-if="selected">{{ slotLabel(selected) }}</template>
      <template v-else>{{ t('orangeChannelCards.chooseSlot') }}</template>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorCoverage, MonitorMatrixRow } from '@/api/channelMonitorV2'
import { buildOrangeTimeline, metricsFor, type OrangeTimelineSlot } from './orangeChannelCardsFormat'

const props = defineProps<{ row: MonitorMatrixRow; coverage: MonitorCoverage; admin: boolean }>()
const { t, locale } = useI18n()
const slots = computed(() => buildOrangeTimeline(props.row, props.coverage))
const selected = ref<OrangeTimelineSlot | null>(null)

watch(slots, (next) => { selected.value = next.find(slot => slot.start === selected.value?.start) ?? null })

function timeLabel(value?: string) {
  if (!value) return '—'
  return new Intl.DateTimeFormat(locale.value || undefined, { hour: '2-digit', minute: '2-digit' }).format(new Date(value))
}

function slotLabel(slot: OrangeTimelineSlot): string {
  const range = timeLabel(slot.start) + '–' + timeLabel(slot.end)
  if (slot.state === 'coverage') return range + ' · ' + t('orangeChannelCards.coverage')
  if (slot.state === 'no-traffic') return range + ' · ' + t('orangeChannelCards.noTraffic')
  const { health, metrics } = slot.bucket!
  const values = metricsFor(slot.bucket!)
  const details = [
    t('orangeChannelCards.' + health.overall),
    t('orangeChannelCards.successRate') + ' ' + values.success,
    t('orangeChannelCards.cacheRate') + ' ' + values.cache,
    t('orangeChannelCards.averageTtft') + ' ' + values.ttft,
  ]
  if (props.admin) details.push(t('orangeChannelCards.requestCount') + ' ' + metrics.request_count)
  return range + ' · ' + details.join(' · ')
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
