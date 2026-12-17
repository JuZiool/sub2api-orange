<template>
  <section class="mt-3">
    <div class="mb-2 flex items-center justify-between gap-2 text-xs text-gray-500 dark:text-gray-400">
      <span>{{ t('orangeChannelCards.recentCalls') }}</span>
      <span class="tabular-nums">{{ t('orangeChannelCards.updated', { time: timeLabel(coverage.data_through) }) }}</span>
    </div>
    <div class="grid grid-cols-[repeat(18,minmax(0,1fr))] gap-1" role="group" :aria-label="t('orangeChannelCards.timelineLabel', { group: row.group_name || row.group_id })">
      <button
        v-for="slot in slots"
        :key="slot.start"
        type="button"
        class="timeline-slot h-3 min-w-0 rounded-sm transition hover:scale-y-125 focus-visible:z-10 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-primary-500"
        :class="[slot.healthClass, { 'opacity-60': slot.state === 'coverage' }]"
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
import { formatMonitorMs, formatMonitorPercent } from '@/features/channel-monitor-v2/monitorFormat'
import { buildOrangeTimeline, orangeHasSamples, orangeHealthLabel, type OrangeTimelineSlot } from './orangeChannelCardsFormat'

const props = defineProps<{ row: MonitorMatrixRow; coverage: MonitorCoverage; admin: boolean }>()
const { t, locale } = useI18n()
const slots = computed(() => buildOrangeTimeline(props.row, props.coverage))
const selected = ref<OrangeTimelineSlot | null>(null)

watch(slots, () => { selected.value = null })

function timeLabel(value?: string) {
  if (!value) return '—'
  return new Intl.DateTimeFormat(locale.value || undefined, { hour: '2-digit', minute: '2-digit' }).format(new Date(value))
}

function slotLabel(slot: OrangeTimelineSlot): string {
  const range = timeLabel(slot.start) + '–' + timeLabel(slot.end)
  if (slot.state === 'coverage') return range + ' · ' + t('orangeChannelCards.coverage')
  if (slot.state === 'no-traffic') return range + ' · ' + t('orangeChannelCards.noTraffic')
  const metrics = slot.bucket!.metrics
  const health = slot.bucket!.health
  const success = health.overall === 'unknown' && health.score == null ? '-' : formatMonitorPercent(1 - metrics.error_rate)
  const details = [orangeHealthLabel(health, orangeHasSamples(slot.bucket!, props.admin), t), t('orangeChannelCards.successRate') + ' ' + success, t('orangeChannelCards.cacheRate') + ' ' + formatMonitorPercent(metrics.cache_rate), t('orangeChannelCards.averageTtft') + ' ' + formatMonitorMs(metrics.ttft.avg_ms)]
  if (props.admin) details.push(t('orangeChannelCards.requestCount') + ' ' + metrics.request_count)
  return range + ' · ' + details.join(' · ')
}
</script>

<style scoped>
.health-score10 { background: #16a34a; }
.health-score9 { background: #22c55e; }
.health-score8 { background: #4ade80; }
.health-score7 { background: #a3e635; }
.health-score6 { background: #facc15; }
.health-score5 { background: #fbbf24; }
.health-score4 { background: #f59e0b; }
.health-score3 { background: #f97316; }
.health-score2, .health-score1, .health-score0 { background: #ef4444; }
.health-healthy { background: #22c55e; }
.health-warning { background: #f59e0b; }
.health-critical { background: #ef4444; }
.health-unknown { background: #9ca3af; }
</style>
