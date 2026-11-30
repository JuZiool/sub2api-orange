<template>
  <AppLayout>
    <main class="mx-auto w-full max-w-6xl space-y-5 p-4 sm:p-6">
      <header class="border-b border-gray-200 pb-4 dark:border-dark-700">
        <h1 class="text-xl font-semibold text-gray-900 dark:text-white">{{ t('orangeDowngradeTest.title') }}</h1>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('orangeDowngradeTest.description') }}</p>
      </header>

      <section class="flex flex-wrap items-center justify-between gap-3 border-b border-gray-200 pb-4 dark:border-dark-700">
        <p class="text-sm text-gray-600 dark:text-gray-300">{{ t('orangeDowngradeTest.lastRun') }} <time v-if="latest.last_run_at">{{ formatTime(latest.last_run_at) }}</time><span v-else>—</span></p>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="loading" @click="load">{{ t('orangeDowngradeTest.refresh') }}</button>
      </section>

      <div v-if="loading" class="py-12 text-center text-sm text-gray-500">{{ t('orangeDowngradeTest.loading') }}</div>
      <div v-else-if="error" role="alert" class="border-y border-red-200 py-4 text-sm text-red-700 dark:border-red-900 dark:text-red-300">
        {{ t('orangeDowngradeTest.loadFailed') }}
        <button type="button" class="btn btn-secondary btn-sm ml-3" @click="load">{{ t('orangeDowngradeTest.retry') }}</button>
      </div>
      <div v-else-if="!latest.results.length" class="border-y border-gray-200 py-12 text-center text-sm text-gray-500 dark:border-dark-700">
        {{ t('orangeDowngradeTest.empty') }}
      </div>
      <div v-else class="overflow-x-auto border-y border-gray-200 dark:border-dark-700">
        <table class="w-full min-w-[760px] text-left text-sm">
          <thead class="bg-gray-50 text-xs text-gray-500 dark:bg-dark-800 dark:text-gray-400">
            <tr>
              <th class="px-3 py-3">{{ t('orangeDowngradeTest.group') }}</th>
              <th class="px-3 py-3">{{ t('orangeDowngradeTest.question') }}</th>
              <th class="px-3 py-3">{{ t('orangeDowngradeTest.answer') }}</th>
              <th class="px-3 py-3">{{ t('orangeDowngradeTest.verdict') }}</th>
              <th class="px-3 py-3">{{ t('orangeDowngradeTest.time') }}</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
            <tr v-for="(row, index) in latest.results" :key="`${row.finished_at}-${index}`" class="align-top">
              <td class="px-3 py-3 font-medium text-gray-900 dark:text-white">{{ row.group_name || '—' }}</td>
              <td class="max-w-sm whitespace-pre-wrap px-3 py-3 text-gray-700 dark:text-gray-300">{{ row.prompt }}</td>
              <td class="max-w-sm whitespace-pre-wrap px-3 py-3 text-gray-700 dark:text-gray-300">
                {{ row.answer || '—' }}
                <span class="mt-1 block text-xs text-gray-500">{{ t('orangeDowngradeTest.expectedAnswer') }}: {{ row.expected_answer }}</span>
              </td>
              <td class="px-3 py-3">
                <span :class="row.passed ? 'text-emerald-700 dark:text-emerald-400' : 'text-rose-700 dark:text-rose-400'">
                  {{ row.passed ? t('orangeDowngradeTest.passed') : row.verdict === 'unknown' ? t('orangeDowngradeTest.unknown') : t('orangeDowngradeTest.failed') }}
                </span>
              </td>
              <td class="whitespace-nowrap px-3 py-3 text-gray-500">{{ formatTime(row.finished_at) }}</td>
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
import { getOrangeDowngradeLatest, type OrangeDowngradeLatest } from '@/api/orangeDowngradeTest'

const { t } = useI18n()
const loading = ref(true)
const error = ref(false)
const latest = ref<OrangeDowngradeLatest>({ last_run_at: '', results: [] })

function formatTime(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

async function load(): Promise<void> {
  loading.value = true
  error.value = false
  try { latest.value = await getOrangeDowngradeLatest() }
  catch { error.value = true }
  finally { loading.value = false }
}

let refreshTimer: ReturnType<typeof setInterval> | undefined

onMounted(() => {
  void load()
  refreshTimer = setInterval(() => { if (!loading.value) void load() }, 60_000)
})
onBeforeUnmount(() => { if (refreshTimer) clearInterval(refreshTimer) })
</script>
