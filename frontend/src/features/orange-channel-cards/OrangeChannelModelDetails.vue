<template>
  <Teleport to="body">
    <div v-if="open" class="fixed inset-0 z-[100] flex justify-end bg-gray-950/45 backdrop-blur-[2px]" @click.self="$emit('close')">
      <aside class="flex h-full w-full max-w-2xl flex-col bg-white shadow-2xl dark:bg-dark-900" role="dialog" aria-modal="true" :aria-label="t('orangeChannelCards.modelDetails')">
        <header class="flex items-start gap-3 border-b border-gray-100 px-5 py-4 dark:border-dark-700">
          <ProviderIcon :provider="group.platform" :size="24" />
          <div class="min-w-0 flex-1">
            <h2 class="truncate text-base font-bold text-gray-900 dark:text-white">{{ group.group_name || t('orangeChannelCards.unnamedGroup') }}</h2>
            <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('orangeChannelCards.modelWindow') }} · {{ updatedAt }}</p>
          </div>
          <button type="button" class="btn btn-ghost btn-icon" :aria-label="t('common.close')" @click="$emit('close')">×</button>
        </header>
        <div class="grid grid-cols-3 gap-3 border-b border-gray-100 p-4 dark:border-dark-700">
          <div v-for="metric in summary" :key="metric.label" class="rounded-xl bg-gray-50 p-3 dark:bg-dark-800">
            <span class="text-xs text-gray-500 dark:text-gray-400">{{ metric.label }}</span>
            <strong class="mt-1 block text-lg tabular-nums text-primary-700 dark:text-primary-300">{{ metric.value }}</strong>
          </div>
        </div>
        <div class="min-h-0 flex-1 overflow-y-auto px-5 pb-6">
          <p class="sticky top-0 bg-white py-4 text-sm font-bold text-gray-900 dark:bg-dark-900 dark:text-white">{{ t('orangeChannelCards.modelsInGroup') }}</p>
          <p v-if="loading" class="py-10 text-center text-sm text-gray-500">{{ t('common.loading') }}</p>
          <p v-else-if="!rows.length" class="py-10 text-center text-sm text-gray-500 dark:text-gray-400">{{ t('orangeChannelCards.noModels') }}</p>
          <div v-else class="space-y-3">
            <article v-for="row in rows" :key="row.model || row.group_id" class="border-b border-gray-100 pb-4 dark:border-dark-700">
              <div class="flex items-center justify-between gap-3">
                <strong class="truncate text-sm text-gray-800 dark:text-gray-100">{{ row.model || t('orangeChannelCards.unnamedModel') }}</strong>
                <span class="shrink-0 rounded-full bg-gray-100 px-2 py-1 text-[10px] text-gray-600 dark:bg-dark-700 dark:text-gray-300">{{ orangeHealthLabel(row.health, orangeHasSamples(row, admin), t) }}</span>
              </div>
              <div class="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-gray-500 dark:text-gray-400">
                <span>{{ t('orangeChannelCards.successRate') }} <b class="text-gray-800 dark:text-gray-200">{{ orangeSuccessRate(row.health, row.metrics.error_rate, orangeHasSamples(row, admin)) }}</b></span>
                <span>{{ t('orangeChannelCards.cacheRate') }} <b class="text-gray-800 dark:text-gray-200">{{ orangeCacheRate(row.health, row.metrics.cache_rate, orangeHasSamples(row, admin)) }}</b></span>
                <span>{{ t('orangeChannelCards.averageTtft') }} <b class="text-gray-800 dark:text-gray-200">{{ orangeAverageTtft(row.health, row.metrics.ttft.avg_ms, orangeHasSamples(row, admin)) }}</b></span>
                <span v-if="admin">{{ t('orangeChannelCards.requestCount') }} <b class="text-gray-800 dark:text-gray-200">{{ row.metrics.request_count }}</b></span>
              </div>
              <OrangeChannelTimeline :row="row" :coverage="coverage" :admin="admin" />
            </article>
          </div>
        </div>
      </aside>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorCoverage, MonitorMatrixRow } from '@/api/channelMonitorV2'
import ProviderIcon from '@/components/user/monitor/ProviderIcon.vue'
import OrangeChannelTimeline from './OrangeChannelTimeline.vue'
import { orangeAverageTtft, orangeCacheRate, orangeHasSamples, orangeHealthLabel, orangeSuccessRate } from './orangeChannelCardsFormat'

const props = defineProps<{ open: boolean; group: MonitorMatrixRow; rows: MonitorMatrixRow[]; coverage: MonitorCoverage; loading: boolean; admin: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { t, locale } = useI18n()
const summary = computed(() => [
  { label: t('orangeChannelCards.successRate'), value: orangeSuccessRate(props.group.health, props.group.metrics.error_rate, orangeHasSamples(props.group, props.admin)) },
  { label: t('orangeChannelCards.cacheRate'), value: orangeCacheRate(props.group.health, props.group.metrics.cache_rate, orangeHasSamples(props.group, props.admin)) },
  { label: t('orangeChannelCards.averageTtft'), value: orangeAverageTtft(props.group.health, props.group.metrics.ttft.avg_ms, orangeHasSamples(props.group, props.admin)) },
])
const updatedAt = computed(() => props.coverage.data_through ? new Intl.DateTimeFormat(locale.value || undefined, { dateStyle: 'short', timeStyle: 'short' }).format(new Date(props.coverage.data_through)) : '—')

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') emitClose()
}
function emitClose() { if (props.open) emit('close') }
onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>
