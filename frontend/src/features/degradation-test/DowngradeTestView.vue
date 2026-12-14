<template>
  <AppLayout>
    <main class="space-y-5">
      <section class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-200 pb-4 dark:border-dark-700">
        <p class="text-sm text-gray-600 dark:text-gray-300">{{ t('orangeDowngradeTest.lastRun') }} <time v-if="latest?.last_run_at" :datetime="latest.last_run_at">{{ formatTime(latest.last_run_at) }}</time><span v-else>—</span></p>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="loading" @click="load()">{{ t('orangeDowngradeTest.refresh') }}</button>
        <span v-if="latest && error" role="alert" class="text-sm text-amber-700 dark:text-amber-400">
          {{ t('orangeDowngradeTest.refreshFailed') }}
        </span>
      </section>

      <div v-if="!latest && loading" class="py-12 text-center text-sm text-gray-500">{{ t('orangeDowngradeTest.loading') }}</div>
      <div v-else-if="!latest" role="alert" class="border-y border-red-200 py-4 text-sm text-red-700 dark:border-red-900 dark:text-red-300">
        {{ t('orangeDowngradeTest.loadFailed') }}
        <button type="button" class="btn btn-secondary btn-sm ml-3" @click="load()">{{ t('orangeDowngradeTest.retry') }}</button>
      </div>
      <div v-else-if="!latest.results.length" class="border-y border-gray-200 py-12 text-center text-sm text-gray-500 dark:border-dark-700">
        {{ t('orangeDowngradeTest.empty') }}
      </div>
      <div v-else class="overflow-x-auto border-y border-gray-200 dark:border-dark-700">
        <table class="w-full min-w-[980px] text-left text-sm">
          <thead class="bg-gray-50 text-xs uppercase text-gray-500 dark:bg-dark-800 dark:text-gray-400">
            <tr>
              <th class="px-3 py-2">{{ t('orangeDowngradeTest.group') }}</th>
              <th class="px-3 py-2">{{ t('orangeDowngradeTest.question') }}</th>
              <th class="px-3 py-2">{{ t('orangeDowngradeTest.answer') }}</th>
              <th class="px-3 py-2">{{ t('orangeDowngradeTest.verdict') }}</th>
              <th class="px-3 py-2">{{ t('orangeDowngradeTest.time') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
            <tr v-for="(row, index) in latest.results" :key="`${row.group_id}-${index}`" class="align-top">
              <td class="px-3 py-3">
                <div class="font-medium text-gray-900 dark:text-white">{{ row.group_name || '—' }}</div>
                <div class="text-xs text-gray-500">{{ row.group_platform }}</div>
                <div class="mt-1 text-xs text-gray-500">{{ t('orangeDowngradeTest.results.model') }}: {{ row.model || '—' }}</div>
                <div class="text-xs text-gray-500">{{ t('orangeDowngradeTest.results.effort') }}: {{ row.reasoning_effort || '—' }}</div>
              </td>
              <td class="max-w-[22rem] whitespace-pre-wrap px-3 py-3 text-gray-700 dark:text-gray-300">{{ row.prompt }}</td>
              <td class="max-w-[26rem] px-3 py-3 text-gray-700 dark:text-gray-300">
                <details v-if="row.answer" open>
                  <summary class="cursor-pointer text-primary-700 dark:text-primary-300">{{ t('orangeDowngradeTest.results.showAnswer') }}</summary>
                  <pre class="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-words rounded bg-gray-50 p-3 text-xs dark:bg-dark-800">{{ row.answer }}</pre>
                </details>
                <span v-else class="text-gray-400">{{ row.error_message || '—' }}</span>
                <div class="mt-1 text-xs text-gray-500">{{ t('orangeDowngradeTest.expectedAnswer') }}: {{ row.expected_answer }}</div>
              </td>
              <td class="px-3 py-3" :class="row.passed ? 'font-semibold text-emerald-700 dark:text-emerald-400' : row.verdict === 'unknown' ? 'font-semibold text-gray-600 dark:text-gray-300' : 'font-semibold text-red-700 dark:text-red-400'">
                {{ row.passed ? t('orangeDowngradeTest.passed') : row.verdict === 'unknown' ? t('orangeDowngradeTest.unknown') : t('orangeDowngradeTest.failed') }}
              </td>
              <RequestTiming :started-at="row.started_at" :duration-ms="row.duration_ms" />
            </tr>
          </tbody>
        </table>
      </div>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import RequestTiming from './RequestTiming.vue'
import { getOrangeDowngradeLatest, type OrangeDowngradeLatest } from '@/api/orangeDowngradeTest'

const { t } = useI18n()
const loading = ref(true)
const error = ref(false)
const latest = ref<OrangeDowngradeLatest | null>(null)
let pending = false

function formatTime(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

async function load(silent = false): Promise<void> {
  if (pending) return
  pending = true
  // Orange 特有：空结果也是有效快照，轮询和手动刷新都不卸载已有表格。
  loading.value = !silent || !latest.value
  try {
    latest.value = await getOrangeDowngradeLatest()
    error.value = false
  } catch {
    error.value = true
  } finally {
    pending = false
    loading.value = false
  }
}

let refreshTimer: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  void load()
  refreshTimer = setInterval(() => { void load(true) }, 60_000)
})
onBeforeUnmount(() => { if (refreshTimer) clearInterval(refreshTimer) })
</script>
