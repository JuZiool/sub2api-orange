<template>
  <AppLayout>
    <section class="flex h-[calc(100dvh-8rem)] min-h-[440px] flex-col gap-4">
      <header class="flex shrink-0 flex-wrap items-center justify-between gap-3">
        <div>
          <h1 class="text-xl font-black text-gray-900 dark:text-white">{{ t('channelMonitorV2.title') }}</h1>
          <p class="mt-1 flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400">
            <span class="h-2 w-2 rounded-full" :class="loading ? 'bg-gray-400' : 'bg-emerald-500'" aria-hidden="true" />
            <span v-if="matrix?.coverage.data_through">{{ t('orangeChannelCards.updated', { time: formatTime(matrix.coverage.data_through) }) }}</span>
            <span v-else>{{ t('common.loading') }}</span>
            <span v-if="matrix && !matrix.coverage.coverage_complete && !bootstrapActive" class="badge badge-warning">{{ t('channelMonitorV2.partialCoverage') }}</span>
            <span v-if="bootstrapActive" class="badge badge-primary">{{ t('channelMonitorV2.bootstrap.progress', { percent: bootstrapPercent }) }}</span>
          </p>
        </div>
        <button type="button" class="btn btn-secondary btn-icon" :aria-label="t('common.refresh')" :disabled="loading" @click="reload()">
          <Icon name="refresh" size="sm" :class="loading ? 'animate-spin' : ''" />
        </button>
      </header>

      <div v-if="loading && !matrix" class="flex min-h-0 flex-1 items-center justify-center text-sm text-gray-500">{{ t('common.loading') }}</div>
      <div v-else-if="matrix?.items.length" class="min-h-0 flex-1 overflow-y-auto pb-2 pr-1">
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
          <OrangeChannelGroupCard
            v-for="row in cardRows"
            :key="row.platform + ':' + row.group_id"
            :row="row"
            :coverage="matrix.coverage"
            :multiplier="multipliers.get(Number(row.group_id))"
            :admin="isAdmin"
            @models="openModels"
          />
        </div>
      </div>
      <div v-else class="flex min-h-0 flex-1 items-center justify-center rounded-2xl border border-dashed border-gray-300 text-sm text-gray-500 dark:border-dark-700 dark:text-gray-400">
        {{ t(bootstrapActive ? 'channelMonitorV2.bootstrap.title' : 'orangeChannelCards.empty') }}
      </div>

      <footer class="flex shrink-0 flex-wrap items-center justify-between gap-x-5 gap-y-2 border-t border-gray-200 bg-white px-4 py-3 text-[11px] text-gray-600 shadow-[0_-5px_16px_rgba(23,53,75,0.05)] dark:border-dark-700 dark:bg-dark-800 dark:text-gray-300">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-2" :aria-label="t('orangeChannelCards.legend')">
          <span>{{ t('orangeChannelCards.bucketSize') }}</span>
          <span class="inline-flex items-center gap-1.5"><i class="legend-dot bg-emerald-500" />{{ t('orangeChannelCards.healthy') }}</span>
          <span class="inline-flex items-center gap-1.5"><i class="legend-dot bg-amber-500" />{{ t('orangeChannelCards.warning') }}</span>
          <span class="inline-flex items-center gap-1.5"><i class="legend-dot bg-red-500" />{{ t('orangeChannelCards.critical') }}</span>
          <span class="inline-flex items-center gap-1.5"><i class="legend-dot bg-gray-400" />{{ t('orangeChannelCards.noTraffic') }}</span>
          <span class="inline-flex items-center gap-1.5"><i class="legend-dot bg-gray-300" />{{ t('orangeChannelCards.coverage') }}</span>
        </div>
        <p class="m-0">{{ t('orangeChannelCards.privacyHint') }}</p>
      </footer>
    </section>

    <OrangeChannelModelDetails
      :open="Boolean(selectedGroup && drawerOpen)"
      :group="selectedGroup || emptyGroup"
      :rows="modelRows"
      :coverage="modelCoverage || matrix?.coverage || emptyCoverage"
      :loading="modelsLoading"
      :admin="isAdmin"
      @close="closeModels"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorCoverage, MonitorMatrixResponse, MonitorMatrixRow, MonitorSnapshot } from '@/api/channelMonitorV2'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { getOrangeGroupMatrix, getOrangeGroupModels, getOrangeGroupMultipliers, getOrangeMonitorSnapshot } from './api/orange'
import OrangeChannelGroupCard from './OrangeChannelGroupCard.vue'
import OrangeChannelModelDetails from './OrangeChannelModelDetails.vue'

const { t, locale } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()
const isAdmin = computed(() => authStore.isAdmin)
const matrix = ref<MonitorMatrixResponse | null>(null)
const snapshot = ref<MonitorSnapshot | null>(null)
const multipliers = ref(new Map<number, number>())
const loading = ref(false)
const selectedGroup = ref<MonitorMatrixRow | null>(null)
const modelRows = ref<MonitorMatrixRow[]>([])
const modelCoverage = ref<MonitorCoverage | null>(null)
const modelsLoading = ref(false)
const drawerOpen = ref(false)
let controller: AbortController | null = null
let sequence = 0
let timer: number | null = null
let modelController: AbortController | null = null

const cardRows = computed(() => (matrix.value?.items || []).filter((row) => Number(row.group_id) > 0))
const bootstrapActive = computed(() => Boolean(snapshot.value?.coverage.bootstrap?.active))
const bootstrapPercent = computed(() => Math.max(0, Math.min(100, Math.round(snapshot.value?.coverage.bootstrap?.progress_percent || 0))) )
const emptyGroup = { platform: '', group_id: 0, group_name: '', metrics: { error_rate: 0, cache_rate: 0, request_count: 0, ttft: { avg_ms: null } }, health: { overall: 'unknown', error_rate: 'unknown', ttft: 'unknown', cache: 'unknown', minimum_sample: 0 }, buckets: [] } as unknown as MonitorMatrixRow
const emptyCoverage = { requested_start: '', requested_end: '', coverage_start: '', data_through: '', computed_at: '', aggregation_lag_seconds: 0, coverage_complete: false, bucket_seconds: 300 } as MonitorCoverage

function formatTime(value: string) {
  return new Intl.DateTimeFormat(locale.value || undefined, { hour: '2-digit', minute: '2-digit' }).format(new Date(value))
}

function scheduleRefresh() {
  if (timer != null) window.clearInterval(timer)
  const seconds = bootstrapActive.value ? 10 : snapshot.value?.config.refresh_interval_seconds || 60
  timer = window.setInterval(() => { if (!loading.value) void reload() }, Math.max(10, seconds) * 1000)
}

async function reload() {
  controller?.abort()
  const request = new AbortController()
  controller = request
  const id = ++sequence
  loading.value = true
  const results = await Promise.allSettled([
    getOrangeGroupMatrix(isAdmin.value, request.signal),
    getOrangeMonitorSnapshot(isAdmin.value, request.signal),
    getOrangeGroupMultipliers(isAdmin.value),
  ])
  if (id !== sequence) return
  if (results[0].status === 'fulfilled') matrix.value = results[0].value
  else if ((results[0].reason as { name?: string })?.name !== 'CanceledError' && (results[0].reason as { name?: string })?.name !== 'AbortError') appStore.showError(extractApiErrorMessage(results[0].reason, t('channelMonitorV2.loadFailed')))
  if (results[1].status === 'fulfilled') snapshot.value = results[1].value
  if (results[2].status === 'fulfilled') multipliers.value = results[2].value
  loading.value = false
  scheduleRefresh()
}

async function openModels(row: MonitorMatrixRow) {
  selectedGroup.value = row
  modelRows.value = []
  modelCoverage.value = matrix.value?.coverage || null
  drawerOpen.value = true
  modelController?.abort()
  modelController = new AbortController()
  const signal = modelController.signal
  modelsLoading.value = true
  try {
    const result = await getOrangeGroupModels(isAdmin.value, Number(row.group_id), signal)
    if (!signal.aborted && selectedGroup.value?.group_id === row.group_id) {
      modelRows.value = result.items.filter((item) => item.model)
      modelCoverage.value = result.coverage
    }
  } catch (error) {
    if ((error as { name?: string })?.name !== 'CanceledError' && (error as { name?: string })?.name !== 'AbortError') appStore.showError(extractApiErrorMessage(error, t('channelMonitorV2.detailLoadFailed')))
  } finally {
    if (!signal.aborted) modelsLoading.value = false
  }
}

function closeModels() {
  drawerOpen.value = false
  modelController?.abort()
  modelsLoading.value = false
}

onMounted(() => void reload())
onBeforeUnmount(() => {
  controller?.abort()
  modelController?.abort()
  if (timer != null) window.clearInterval(timer)
})
</script>
