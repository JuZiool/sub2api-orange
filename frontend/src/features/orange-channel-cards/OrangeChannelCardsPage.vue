<template>
  <AppLayout class="orange-channel-layout">
    <section class="channel-page flex h-full flex-col gap-4" :inert="!!selectedGroup">
      <header class="grid shrink-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1.5">
        <h1 class="sr-only">{{ t('nav.channelStatus') }}</h1>
        <div class="flex flex-wrap items-center gap-x-6 gap-y-2">
          <OrangeChannelRangeFilter v-model="range" />
          <OrangeChannelSummary v-if="snapshot" :snapshot="snapshot" />
        </div>
        <button type="button" class="btn btn-secondary btn-icon" :aria-label="t('common.refresh')" :disabled="loading" @click="reload()">
          <Icon name="refresh" size="sm" :class="loading ? 'animate-spin' : ''" />
        </button>
        <p class="col-span-2 flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400">
          <span class="h-2 w-2 rounded-full" :class="loading || !matrix ? 'bg-gray-400' : 'bg-emerald-500'" aria-hidden="true" />
          <span v-if="matrix?.coverage.bucket_seconds && matrix.coverage.data_through">{{ t('orangeChannelCards.updated', { time: formatTime(matrix.coverage.data_through) }) }}</span>
          <span v-else-if="loading">{{ t('common.loading') }}</span>
          <span v-if="matrix">{{ t('orangeChannelCards.refresh', { seconds: refreshSeconds }) }}</span>
          <span v-if="matrix?.coverage.bucket_seconds && !matrix.coverage.coverage_complete && !bootstrapActive" class="badge badge-warning">{{ t('channelMonitorV2.partialCoverage') }}</span>
          <span v-if="bootstrapActive" class="badge badge-primary">{{ t('channelMonitorV2.bootstrap.progress', { percent: bootstrapPercent }) }}</span>
        </p>
      </header>

      <div v-if="loading && !matrix" class="flex min-h-0 flex-1 items-center justify-center text-sm text-gray-500">{{ t('common.loading') }}</div>
      <div v-else-if="matrix && cardRows.length" class="min-h-0 flex-1 overflow-y-auto pb-2 pr-1">
        <div class="group-grid grid gap-4">
          <OrangeChannelGroupCard
            v-for="row in cardRows"
            :key="row.platform + ':' + row.group_id"
            :row="row"
            :coverage="matrix.coverage"
            :multiplier="multipliers.get(Number(row.group_id))"
            :history="history"
            @models="openModels"
          />
        </div>
      </div>
      <div v-else class="flex min-h-0 flex-1 items-center justify-center rounded-2xl border border-dashed border-gray-300 text-sm text-gray-500 dark:border-dark-700 dark:text-gray-400">
        {{ t(bootstrapActive ? 'channelMonitorV2.bootstrap.title' : 'orangeChannelCards.empty') }}
      </div>

      <footer class="flex shrink-0 flex-wrap items-center justify-between gap-x-5 gap-y-2 border-t border-gray-200 bg-white px-4 py-3 text-[11px] text-gray-600 shadow-[0_-5px_16px_rgba(23,53,75,0.05)] dark:border-dark-700 dark:bg-dark-800 dark:text-gray-300">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-2" :aria-label="t('orangeChannelCards.legend')">
          <span>{{ t('orangeChannelCards.bucketSize.' + range) }}</span>
          <span v-for="(key, color) in legend" :key="key" class="inline-flex items-center gap-1.5">
            <i class="orange-status-color h-2 w-2 rounded-full" :class="'health-' + color" />{{ t('orangeChannelCards.' + key) }}
          </span>
        </div>
        <OrangeDowngradeLegend v-if="history" />
        <p class="m-0"><span v-if="!isAdmin">{{ t('orangeChannelCards.privacyHint') }} · </span>{{ t('orangeChannelCards.chooseSlot') }}</p>
      </footer>
    </section>

    <OrangeChannelModelDetails
      v-if="selectedGroup && matrix"
      :group="selectedGroup"
      :rows="modelRows"
      :coverage="modelCoverage || matrix.coverage"
      :loading="modelsLoading"
      :history="history"
      @close="closeModels"
    />
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorCoverage, MonitorMatrixResponse, MonitorMatrixRow, MonitorRange, MonitorSnapshot } from '@/api/channelMonitorV2'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { getOrangeCheckHistory, getOrangeGroupMatrix, getOrangeGroupModels, getOrangeGroupMultipliers, getOrangeMonitorSnapshot, type OrangeCheckHistory } from './api/orange'
import OrangeDowngradeLegend from './OrangeDowngradeLegend.vue'
import OrangeChannelGroupCard from './OrangeChannelGroupCard.vue'
import OrangeChannelModelDetails from './OrangeChannelModelDetails.vue'
import OrangeChannelRangeFilter from './OrangeChannelRangeFilter.vue'
import OrangeChannelSummary from './OrangeChannelSummary.vue'

const { t, locale } = useI18n()
const authStore = useAuthStore()
const appStore = useAppStore()
const isAdmin = computed(() => authStore.isAdmin)
const range = ref<MonitorRange>('90m')
const matrix = ref<MonitorMatrixResponse | null>(null)
const history = shallowRef<OrangeCheckHistory>()
const snapshot = ref<MonitorSnapshot | null>(null)
const multipliers = ref(new Map<number, number>())
const loading = ref(false)
const selectedGroup = ref<MonitorMatrixRow | null>(null)
const modelRows = ref<MonitorMatrixRow[]>([])
const modelCoverage = ref<MonitorCoverage | null>(null)
const modelsLoading = ref(false)
const legend = { healthy: 'healthy', warning: 'warning', critical: 'critical', idle: 'noTraffic', unknown: 'unknown', pending: 'coverage' }
const refreshSeconds = computed(() => bootstrapActive.value ? 10 : snapshot.value?.config.refresh_interval_seconds || 300)
let controller: AbortController | null = null
let sequence = 0
let timer: number | null = null
let modelController: AbortController | null = null

const cardRows = computed(() => (matrix.value?.items || []).filter((row) => Number(row.group_id) > 0))
const bootstrapActive = computed(() => Boolean(snapshot.value?.coverage.bootstrap?.active))
const bootstrapPercent = computed(() => Math.max(0, Math.min(100, Math.round(snapshot.value?.coverage.bootstrap?.progress_percent || 0))) )

function formatTime(value: string) {
  return new Intl.DateTimeFormat(locale.value || undefined, { hour: '2-digit', minute: '2-digit' }).format(new Date(value))
}

function scheduleRefresh() {
  if (timer != null) window.clearInterval(timer)
  const seconds = refreshSeconds.value
  timer = window.setInterval(() => { if (!loading.value) void reload() }, Math.max(10, seconds) * 1000)
}

async function reload() {
  controller?.abort()
  const request = new AbortController()
  controller = request
  const id = ++sequence
  loading.value = true
  // 检测历史独立刷新，慢请求或失败均不阻塞调用状态。
  void getOrangeCheckHistory(isAdmin.value, request.signal).catch(() => undefined).then(data => {
    if (id === sequence && !request.signal.aborted) history.value = data?.visible ? data : undefined
  })
  const results = await Promise.allSettled([
    getOrangeGroupMatrix(isAdmin.value, range.value, request.signal),
    getOrangeMonitorSnapshot(isAdmin.value, range.value, request.signal),
    getOrangeGroupMultipliers(isAdmin.value),
  ])
  if (id !== sequence || request.signal.aborted) return
  matrix.value = results[0].status === 'fulfilled' ? results[0].value : null
  if (results[0].status === 'rejected') {
    appStore.showError(extractApiErrorMessage(results[0].reason, t('channelMonitorV2.loadFailed')))
  }
  snapshot.value = results[1].status === 'fulfilled' ? results[1].value : null
  multipliers.value = results[2].status === 'fulfilled' ? results[2].value : new Map()
  const current = selectedGroup.value
  if (current) {
    const next = cardRows.value.find(row => row.group_id === current.group_id && row.platform === current.platform)
    if (next) void openModels(next)
    else closeModels()
  }
  loading.value = false
  scheduleRefresh()
}

async function openModels(row: MonitorMatrixRow) {
  selectedGroup.value = row
  modelRows.value = []
  modelCoverage.value = matrix.value?.coverage || null
  modelController?.abort()
  modelController = new AbortController()
  const signal = modelController.signal
  modelsLoading.value = true
  try {
    const result = await getOrangeGroupModels(isAdmin.value, Number(row.group_id), range.value, signal)
    if (!signal.aborted && selectedGroup.value?.group_id === row.group_id) {
      modelRows.value = (result.items || []).filter(item => item.model && item.platform === row.platform && item.group_id === row.group_id)
      modelCoverage.value = result.coverage
    }
  } catch (error) {
    if ((error as { name?: string })?.name !== 'CanceledError' && (error as { name?: string })?.name !== 'AbortError') appStore.showError(extractApiErrorMessage(error, t('channelMonitorV2.detailLoadFailed')))
  } finally {
    if (!signal.aborted) modelsLoading.value = false
  }
}

function closeModels() {
  selectedGroup.value = null
  modelRows.value = []
  modelController?.abort()
  modelsLoading.value = false
}

watch([() => authStore.user?.id, isAdmin, range], () => {
  controller?.abort()
  if (timer != null) window.clearInterval(timer)
  closeModels()
  matrix.value = null
  history.value = undefined
  snapshot.value = null
  multipliers.value.clear()
  if (authStore.user) void reload()
}, { immediate: true, flush: 'sync' })
onBeforeUnmount(() => {
  controller?.abort()
  modelController?.abort()
  if (timer != null) window.clearInterval(timer)
})
</script>

<style scoped>
.orange-channel-layout :deep(.orange-layout-main) {
  height: 100dvh;
  min-height: 0;
  display: grid;
  grid-template-rows: auto minmax(0, 1fr);
  grid-template-columns: minmax(0, 1fr);
}
.orange-channel-layout :deep(main) { min-height: 0; padding: 0; }
.channel-page { container-type: inline-size; }
.channel-page > header { padding: 1.25rem clamp(1rem, 2.2cqw, 2rem) 0; }
.channel-page > div { padding-inline: clamp(1rem, 2.2cqw, 2rem); }
.group-grid { grid-template-columns: minmax(0, 1fr); }
@container (min-width: 610px) { .group-grid { grid-template-columns: repeat(2, minmax(0,1fr)); } }
@container (min-width: 900px) { .group-grid { grid-template-columns: repeat(3, minmax(0,1fr)); } }
@container (min-width: 1200px) { .group-grid { grid-template-columns: repeat(4, minmax(0,1fr)); } }
</style>
