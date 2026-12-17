<template>
  <section v-if="timeline.show" class="check-timeline mt-3">
    <div class="mb-2 flex items-center justify-between gap-1 text-xs text-gray-500 dark:text-gray-400">
      <span>{{ t('orangeChannelCards.check.title') }}</span>
      <span class="inline-flex shrink-0 items-center gap-1.5 font-medium">
        <i class="h-2 w-2 rounded-full" :class="checkColors[latestColor]" />
        {{ label(timeline.status) }}
      </span>
    </div>
    <div v-if="slots.length" class="flex gap-1 overflow-x-auto" role="group" :aria-label="t('orangeChannelCards.check.title')">
      <button
        v-for="slot in slots"
        :key="slot.start"
        type="button"
        class="check-cell h-6 min-w-2 flex-1 rounded-sm border-y-[6px] border-transparent bg-clip-padding transition-all focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary-500"
        :class="checkColors[slot.state]"
        :aria-pressed="selected?.start === slot.start"
        :aria-label="[name, stamp(slot), label(slot.state), ...details(slot).flat()].join(' · ')"
        @pointerenter="enter($event, slot)"
        @pointerleave="leave"
        @focus="open($event, slot)"
        @blur="blur"
        @click="click($event, slot)"
      />
    </div>
    <div v-else class="flex h-6 items-center gap-1" aria-hidden="true">
      <span v-for="n in 6" :key="n" class="h-3 flex-1 rounded-sm bg-gray-100 dark:bg-dark-700" />
    </div>
    <div class="mt-1 flex justify-between text-[10px] text-gray-400">
      <span v-for="at in [timeline.from, (timeline.from + timeline.to) / 2, timeline.to]" :key="at">{{ Number.isFinite(at) ? time.format(at) : '—' }}</span>
    </div>
    <OrangeChannelSlotTooltip
      v-if="selected && current"
      :anchor="current.anchor"
      :name="name"
      :status="label(selected.state)"
      :range="stamp(selected)"
      :badge-class="checkBadges[selected.state]"
      @close="close"
    >
      <dl v-if="selected.check" class="space-y-1">
        <div v-for="[key, value] in details(selected)" :key="key" class="flex justify-between gap-3">
          <dt class="shrink-0">{{ key }}</dt>
          <dd class="min-w-0 break-words text-right font-semibold tabular-nums text-gray-900 dark:text-white">{{ value }}</dd>
        </div>
      </dl>
      <span v-else>{{ t('orangeChannelCards.check.empty') }}</span>
    </OrangeChannelSlotTooltip>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorCoverage, MonitorMatrixRow } from '@/api/channelMonitorV2'
import type { OrangeCheckHistory } from './api/orange'
import OrangeChannelSlotTooltip from './OrangeChannelSlotTooltip.vue'
import { buildCheckTimeline, checkBadges, checkColors, type CheckSlot } from './orangeDowngradeTimelineFormat'
import { useOrangeTimelineTooltip } from './useOrangeTimelineTooltip'

const props = defineProps<{ history: OrangeCheckHistory; row: MonitorMatrixRow; coverage: MonitorCoverage }>()
const { t, locale } = useI18n()
const timeline = computed(() => buildCheckTimeline(props.history, props.row, props.coverage))
const slots = computed(() => timeline.value.slots)
const latestColor = computed(() => {
  const status = timeline.value.status
  return status === 'waiting' || status === 'disabled' || status === 'paused' ? 'missing' : status
})
const name = computed(() => props.row.group_name || t('orangeChannelCards.unnamedGroup'))
const { current, selected, enter, leave, open, click, blur, close } = useOrangeTimelineTooltip(slots)
const time = computed(() => new Intl.DateTimeFormat(locale.value, { hour: '2-digit', minute: '2-digit' }))
const date = computed(() => new Intl.DateTimeFormat(locale.value, {
  month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit',
}))
const label = (key: string) => t('orangeChannelCards.check.' + key)
const stamp = (slot: CheckSlot) => date.value.format(Date.parse(slot.check?.started_at ?? slot.start))

function details(slot: CheckSlot) {
  const check = slot.check
  if (!check) return []
  const rows = [[label('model'), check.model], [label('effort'), check.effort || '—']]
  if (check.finished_at) {
    const ms = Date.parse(check.finished_at) - Date.parse(check.started_at)
    rows.push([label('score'), check.passed + ' / ' + check.total])
    if (check.errors) rows.push([label('uncertain'), String(check.errors)])
    rows.push([label('duration'), ms >= 0 ? (ms / 1000).toFixed(2) + 's' : '—'])
  }
  return rows
}
</script>

<style scoped>
.check-cell[aria-pressed="true"] { border-block-width: 4px; }
</style>
