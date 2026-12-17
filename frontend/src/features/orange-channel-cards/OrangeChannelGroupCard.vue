<template>
  <article class="card min-w-0 overflow-hidden !rounded-2xl border border-gray-200 p-4 shadow-sm dark:border-dark-700 dark:!bg-dark-800">
    <header class="flex min-h-12 items-start gap-3">
      <span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-primary-50 text-primary-600 dark:bg-primary-900/30 dark:text-primary-300">
        <ProviderIcon :provider="row.platform" :size="20" />
      </span>
      <div class="min-w-0 flex-1">
        <h2 class="truncate text-sm font-bold text-gray-900 dark:text-white" :title="row.group_name || t('orangeChannelCards.unnamedGroup')">{{ row.group_name || t('orangeChannelCards.unnamedGroup') }}</h2>
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">
          {{ t('orangeChannelCards.multiplier') }}
          <strong class="ml-1 rounded bg-primary-50 px-1.5 py-0.5 font-semibold text-primary-700 dark:bg-primary-900/40 dark:text-primary-200">{{ multiplierLabel }}</strong>
        </p>
      </div>
      <span class="shrink-0 rounded-full px-2 py-1 text-[10px] font-semibold" :class="statusStyle">{{ status }}</span>
    </header>

    <div class="my-3 grid grid-cols-3 divide-x divide-gray-100 border-y border-gray-100 py-3 dark:divide-dark-700 dark:border-dark-700">
      <div class="min-w-0 px-2 first:pl-0">
        <div class="truncate text-[10px] text-gray-500 dark:text-gray-400">{{ t('orangeChannelCards.successRate') }}</div>
        <div class="mt-1 truncate text-base font-bold tabular-nums" :class="successStyle">{{ success }}</div>
      </div>
      <div class="min-w-0 px-2">
        <div class="truncate text-[10px] text-gray-500 dark:text-gray-400">{{ t('orangeChannelCards.cacheRate') }}</div>
        <div class="mt-1 truncate text-base font-bold tabular-nums text-gray-800 dark:text-gray-100">{{ cache }}</div>
      </div>
      <div class="min-w-0 px-2 pr-0">
        <div class="truncate text-[10px] text-gray-500 dark:text-gray-400">{{ t('orangeChannelCards.averageTtft') }}</div>
        <div class="mt-1 truncate text-base font-bold tabular-nums text-gray-800 dark:text-gray-100">{{ ttft }}</div>
      </div>
    </div>

    <OrangeChannelTimeline :row="row" :coverage="coverage" :admin="admin" />
    <button type="button" class="btn btn-ghost mt-3 min-h-9 w-full justify-start !px-1 text-left text-sm font-semibold text-primary-700 dark:text-primary-300" @click="$emit('models', row)">
      {{ t('orangeChannelCards.modelDetails') }} <span aria-hidden="true" class="ml-1">›</span>
    </button>
  </article>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorCoverage, MonitorMatrixRow } from '@/api/channelMonitorV2'
import ProviderIcon from '@/components/user/monitor/ProviderIcon.vue'
import OrangeChannelTimeline from './OrangeChannelTimeline.vue'
import { orangeAverageTtft, orangeCacheRate, orangeHasSamples, orangeHealthLabel, orangeSuccessRate } from './orangeChannelCardsFormat'

const props = defineProps<{ row: MonitorMatrixRow; coverage: MonitorCoverage; multiplier?: number; admin: boolean }>()
defineEmits<{ models: [row: MonitorMatrixRow] }>()
const { t } = useI18n()
const hasSamples = computed(() => orangeHasSamples(props.row, props.admin))
const status = computed(() => orangeHealthLabel(props.row.health, hasSamples.value, t))
const success = computed(() => orangeSuccessRate(props.row.health, props.row.metrics.error_rate, hasSamples.value))
const cache = computed(() => orangeCacheRate(props.row.health, props.row.metrics.cache_rate, hasSamples.value))
const ttft = computed(() => orangeAverageTtft(props.row.health, props.row.metrics.ttft.avg_ms, hasSamples.value))
const multiplierLabel = computed(() => props.multiplier == null ? '—' : new Intl.NumberFormat(undefined, { maximumFractionDigits: 4 }).format(props.multiplier) + '×')
const statusStyle = computed(() => {
  if (!hasSamples.value || props.row.health.overall === 'unknown') return 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'
  if (props.row.health.overall === 'critical') return 'bg-red-50 text-red-700 dark:bg-red-900/25 dark:text-red-300'
  if (props.row.health.overall === 'warning') return 'bg-amber-50 text-amber-700 dark:bg-amber-900/25 dark:text-amber-300'
  return 'bg-emerald-50 text-emerald-700 dark:bg-emerald-900/25 dark:text-emerald-300'
})
const successStyle = computed(() => props.row.health.overall === 'critical' ? 'text-red-600 dark:text-red-400' : props.row.health.overall === 'warning' ? 'text-amber-600 dark:text-amber-400' : props.row.health.overall === 'unknown' ? 'text-gray-700 dark:text-gray-200' : 'text-emerald-600 dark:text-emerald-400')
</script>
