<template>
  <AppLayout>
    <main class="space-y-5">
      <header class="border-b border-gray-200 pb-4 dark:border-dark-700">
        <h1 class="text-xl font-semibold text-gray-900 dark:text-white">{{ t('orangeDowngradeTest.title') }}</h1>
        <p class="mt-1 max-w-4xl text-sm text-gray-500 dark:text-gray-400">{{ t('orangeDowngradeTest.settingsDescription') }}</p>
      </header>

      <div v-if="loading" class="py-16 text-center text-sm text-gray-500">{{ t('orangeDowngradeTest.loading') }}</div>

      <nav v-if="!loading" class="flex flex-wrap gap-2 border-b border-gray-200 pb-3 dark:border-dark-700" role="tablist">
        <button v-for="tab in tabs" :key="tab.id" type="button" role="tab" :aria-selected="step === tab.id" class="btn btn-sm" :class="step === tab.id ? 'btn-primary' : 'btn-secondary'" @click="step = tab.id">
          {{ t(tab.label) }}
        </button>
      </nav>

      <section v-if="!loading && step === 1" class="space-y-4">
        <StepGroups :groups="groups" :selected="selectedGroups" :loading="groupsLoading" :error="groupError" @update:selected="updateSelection" @reload="loadGroups" />
        <p v-if="selectionNotice" role="status" class="text-sm text-amber-700 dark:text-amber-400">{{ selectionNotice }}</p>
        <div class="flex flex-wrap items-center justify-between gap-3 border-t border-gray-200 pt-4 dark:border-dark-700">
          <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('orangeIQTest.groups.requestNote') }}</p>
          <button type="button" class="btn btn-primary" :disabled="!config.group_ids.length || running" @click="step = 2">{{ t('orangeIQTest.actions.next') }}</button>
        </div>
      </section>

      <section v-else-if="!loading && step === 2" class="space-y-5" aria-labelledby="downgrade-question-heading">
        <div>
          <h2 id="downgrade-question-heading" class="text-base font-semibold text-gray-900 dark:text-white">{{ t('orangeDowngradeTest.settings.title') }}</h2>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('orangeIQTest.question.groupsCount', { count: config.group_ids.length }) }}</p>
        </div>

        <div class="grid gap-4 lg:grid-cols-2">
          <label class="min-w-0">
            <span class="input-label">{{ t('orangeIQTest.question.preset') }}</span>
            <select v-model="preset" class="input w-full" :disabled="running" @change="switchPreset">
              <option value="candy">{{ t('orangeIQTest.question.candy') }}</option>
              <option value="custom">{{ t('orangeIQTest.question.custom') }}</option>
            </select>
          </label>
          <label class="min-w-0">
            <span class="input-label">{{ t('orangeIQTest.question.mode') }}</span>
            <select v-model="config.questions[0].match_mode" class="input w-full" :disabled="running">
              <option value="integer">{{ t('orangeIQTest.question.integer') }}</option>
              <option value="text">{{ t('orangeIQTest.question.text') }}</option>
            </select>
          </label>
        </div>

        <label class="block">
          <span class="input-label">{{ t('orangeIQTest.question.prompt') }}</span>
          <textarea v-model="config.questions[0].prompt" rows="9" maxlength="8192" class="input w-full font-mono text-sm" :disabled="running" />
          <span class="mt-1 block text-right text-xs" :class="promptTooLong ? 'text-red-600' : 'text-gray-500'">{{ promptLength }} / 8192</span>
        </label>
        <div class="grid gap-4 lg:grid-cols-2">
          <label>
            <span class="input-label">{{ t('orangeIQTest.question.expected') }}</span>
            <input v-model="config.questions[0].expected_answer" type="text" maxlength="1000" class="input w-full" :disabled="running" />
          </label>
          <label>
            <span class="input-label">{{ t('orangeIQTest.question.model') }}</span>
            <select v-model="config.model" class="input w-full" :disabled="running">
              <option value="">{{ t('orangeIQTest.question.modelPlaceholder') }}</option>
              <option v-for="model in modelOptions" :key="model" :value="model">{{ model }}</option>
            </select>
          </label>
        </div>
        <div class="grid gap-4 lg:grid-cols-4">
          <label class="min-w-0">
            <span class="input-label">{{ t('orangeIQTest.question.model') }} · {{ t('orangeIQTest.question.unverified') }}</span>
            <input v-model="config.model" type="text" maxlength="200" class="input w-full" :placeholder="t('orangeIQTest.question.modelPlaceholder')" :disabled="running" />
          </label>
          <label>
            <span class="input-label">{{ t('orangeIQTest.question.effort') }}</span>
            <select v-model="config.reasoning_effort" class="input w-full" :disabled="running">
              <option value="">{{ t('orangeIQTest.question.effortDefault') }}</option>
              <option v-for="effort in effortOptions" :key="effort" :value="effort">{{ effort }}</option>
            </select>
          </label>
          <label>
            <span class="input-label">{{ t('orangeDowngradeTest.settings.cron') }}</span>
            <input v-model="config.cron_expression" class="input w-full font-mono" maxlength="100" :disabled="running" placeholder="0 * * * *" />
          </label>
          <label>
            <span class="input-label">{{ t('orangeDowngradeTest.settings.concurrency') }}</span>
            <input v-model.number="config.concurrency" type="number" min="1" :max="MAX_CONCURRENCY" step="1" class="input w-full" :disabled="running" />
          </label>
        </div>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('orangeDowngradeTest.settings.cronHint') }}</p>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('orangeDowngradeTest.settings.concurrencyHint') }}</p>
        <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
          <input v-model="config.append_answer_only" type="checkbox" :disabled="running" />
          <span>{{ t('orangeIQTest.question.append') }}</span>
        </label>

        <div class="space-y-3 border-y border-gray-200 py-4 dark:border-dark-700">
          <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('orangeDowngradeTest.settings.switches') }}</h3>
          <label class="flex items-start justify-between gap-4">
            <span class="min-w-0">
              <span class="block text-sm font-medium text-gray-800 dark:text-gray-200">{{ t('orangeDowngradeTest.settings.visibleSwitch') }}</span>
              <span class="mt-1 block text-xs text-gray-500">{{ t('orangeDowngradeTest.settings.visibleHint') }}</span>
            </span>
            <input type="checkbox" class="mt-1 h-4 w-4 accent-primary-600" :checked="visibleEnabled" :disabled="switchSaving || loading" @change="setFeature(ORANGE_FEATURE_KEYS.downgradeTestVisibleEnabled, $event)" />
          </label>
          <label class="flex items-start justify-between gap-4">
            <span class="min-w-0">
              <span class="block text-sm font-medium text-gray-800 dark:text-gray-200">{{ t('orangeDowngradeTest.settings.scheduleSwitch') }}</span>
              <span class="mt-1 block text-xs text-gray-500">{{ t('orangeDowngradeTest.settings.scheduleHint') }}</span>
            </span>
            <input type="checkbox" class="mt-1 h-4 w-4 accent-primary-600" :checked="scheduleEnabled" :disabled="switchSaving || loading" @change="setFeature(ORANGE_FEATURE_KEYS.downgradeTestScheduleEnabled, $event)" />
          </label>
        </div>

        <p role="status" aria-live="polite" class="min-h-5 text-sm" :class="errorMessage ? 'text-rose-700 dark:text-rose-400' : 'text-emerald-700 dark:text-emerald-400'">{{ errorMessage || notice }}</p>

        <div class="flex flex-wrap items-center justify-between gap-3 border-t border-gray-200 pt-4 dark:border-dark-700">
          <button type="button" class="btn btn-secondary" :disabled="running" @click="step = 1">{{ t('orangeIQTest.actions.previous') }}</button>
          <div class="flex gap-2">
            <button type="button" class="btn btn-secondary" :disabled="!canSave || running || saving" @click="save">{{ saving ? t('orangeDowngradeTest.settings.saving') : t('orangeDowngradeTest.settings.save') }}</button>
            <button type="button" class="btn btn-primary" :disabled="!canSave || running" @click="startRun">{{ running ? t('orangeDowngradeTest.settings.running') : t('orangeDowngradeTest.settings.runNow') }}</button>
          </div>
        </div>
      </section>

      <section v-else-if="!loading" class="space-y-4" aria-labelledby="downgrade-results-heading">
        <div class="flex flex-wrap items-end justify-between gap-3">
          <div>
            <h2 id="downgrade-results-heading" class="text-base font-semibold text-gray-900 dark:text-white">{{ t('orangeDowngradeTest.results.title') }}</h2>
            <p class="mt-1 text-sm text-gray-500">{{ t('orangeDowngradeTest.lastRun') }} <time v-if="latest.last_run_at">{{ formatTime(latest.last_run_at) }}</time><span v-else>—</span></p>
          </div>
          <div class="flex flex-wrap gap-2">
            <button type="button" class="btn btn-secondary btn-sm" :disabled="running || loading" @click="loadLatest">{{ t('orangeIQTest.actions.refresh') }}</button>
            <button type="button" class="btn btn-primary btn-sm" :disabled="!canSave || running" @click="startRun">{{ running ? t('orangeDowngradeTest.settings.running') : t('orangeDowngradeTest.settings.runNow') }}</button>
          </div>
        </div>
        <p role="status" aria-live="polite" class="min-h-5 text-sm" :class="errorMessage ? 'text-rose-700 dark:text-rose-400' : 'text-emerald-700 dark:text-emerald-400'">{{ errorMessage || notice }}</p>
        <div class="overflow-x-auto border-y border-gray-200 dark:border-dark-700">
          <table class="w-full min-w-[1120px] text-left text-sm">
            <thead class="bg-gray-50 text-xs uppercase text-gray-500 dark:bg-dark-800 dark:text-gray-400">
              <tr>
                <th class="px-3 py-2">{{ t('orangeDowngradeTest.results.group') }}</th>
                <th class="px-3 py-2">{{ t('orangeDowngradeTest.results.account') }}</th>
                <th class="px-3 py-2">{{ t('orangeDowngradeTest.results.question') }}</th>
                <th class="px-3 py-2">{{ t('orangeDowngradeTest.results.answer') }}</th>
                <th class="px-3 py-2">{{ t('orangeDowngradeTest.results.verdict') }}</th>
                <th class="px-3 py-2">{{ t('orangeDowngradeTest.time') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <tr v-for="(row, index) in latest.results" :key="`${row.finished_at}-${index}`" class="align-top">
                <td class="px-3 py-3">
                  <div class="font-medium text-gray-900 dark:text-white">{{ row.group_name || '—' }}</div>
                  <div class="text-xs text-gray-500">#{{ row.group_id }} · {{ row.group_platform }}</div>
                  <div class="mt-1 text-xs text-gray-500">{{ t('orangeDowngradeTest.results.model') }}: {{ row.model || '—' }}</div>
                  <div class="text-xs text-gray-500">{{ t('orangeDowngradeTest.results.effort') }}: {{ row.reasoning_effort || '—' }}</div>
                </td>
                <td class="px-3 py-3">
                  <div class="font-medium text-gray-900 dark:text-white">{{ row.account_name || '—' }}</div>
                  <div v-if="row.account_id" class="text-xs text-gray-500">#{{ row.account_id }}</div>
                </td>
                <td class="max-w-[22rem] whitespace-pre-wrap px-3 py-3 text-gray-700 dark:text-gray-300">{{ row.prompt }}</td>
                <td class="max-w-[26rem] px-3 py-3 text-gray-700 dark:text-gray-300">
                  <details v-if="row.answer" open>
                    <summary class="cursor-pointer text-primary-700 dark:text-primary-300">{{ t('orangeDowngradeTest.results.showAnswer') }}</summary>
                    <pre class="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-words rounded bg-gray-50 p-3 text-xs dark:bg-dark-800">{{ row.answer }}</pre>
                  </details>
                  <span v-else class="text-gray-400">{{ row.error_message || '—' }}</span>
                  <div class="mt-1 text-xs text-gray-500">{{ t('orangeDowngradeTest.results.expected') }}: {{ row.expected_answer }}</div>
                </td>
                <td class="px-3 py-3" :class="row.passed ? 'font-semibold text-emerald-700 dark:text-emerald-400' : row.verdict === 'unknown' ? 'font-semibold text-gray-600 dark:text-gray-300' : 'font-semibold text-red-700 dark:text-red-400'">
                  {{ row.passed ? t('orangeDowngradeTest.results.passed') : row.verdict === 'unknown' ? t('orangeDowngradeTest.results.unknown') : t('orangeDowngradeTest.results.failed') }}
                </td>
                <RequestTiming :started-at="row.started_at" :duration-ms="row.duration_ms" />
              </tr>
              <tr v-if="!latest.results.length">
                <td colspan="6" class="px-3 py-10 text-center text-sm text-gray-500">{{ t('orangeDowngradeTest.results.empty') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="flex justify-between gap-3 border-t border-gray-200 pt-4 dark:border-dark-700">
          <button type="button" class="btn btn-secondary" @click="step = 2">{{ t('orangeIQTest.actions.previous') }}</button>
        </div>
      </section>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import RequestTiming from './RequestTiming.vue'
import StepGroups from '@/features/iq-test/StepGroups.vue'
import { adminAPI } from '@/api/admin'
import { getAdminOrangeFeatures, updateAdminOrangeFeatures } from '@/api/orange'
import {
  getOrangeDowngradeConfig,
  getOrangeDowngradeLatestForAdmin,
  runOrangeDowngradeNow,
  saveOrangeDowngradeConfig,
  type OrangeDowngradeConfig,
  type OrangeDowngradeLatest
} from '@/api/orangeDowngradeTest'
import { ORANGE_FEATURE_KEYS, useOrangeFeaturesStore } from '@/stores/orangeFeatures'
import type { AdminGroup } from '@/types'

const MAX_GROUPS = 50
const DEFAULT_CONCURRENCY = 2
const MAX_CONCURRENCY = 5
const CANDY_PROMPT = '在一个黑色的袋子里放有三种口味的糖果，每种糖果有两种不同的形状（圆形和五角星形，不同的形状靠手感可以分辨）。现已知不同口味的糖和不同形状的数量统计如下表。参赛者需要在活动前决定摸出的糖果数量，那么，最少取出多少个糖果才能保证手中同时拥有不同形状的苹果味和桃子味的糖？（同时手中有圆形苹果味匹配五角星桃子味糖果，或者有圆形桃子味匹配五角星苹果味糖果都满足要求）\n\n| 形状 | 苹果味 | 桃子味 | 西瓜味 |\n| --- | ---: | ---: | ---: |\n| 圆形 | 7 | 9 | 8 |\n| 五角星形 | 7 | 6 | 4'
const ANSWER_ONLY_SUFFIX = '\n\n只输出最终答案，不要解释。'

type Step = 1 | 2 | 3
const { t } = useI18n()
const orangeFeatures = useOrangeFeaturesStore()
const tabs = [
  { id: 1 as const, label: 'orangeIQTest.tabs.groups' },
  { id: 2 as const, label: 'orangeIQTest.tabs.question' },
  { id: 3 as const, label: 'orangeDowngradeTest.tabs.results' }
]
const step = ref<Step>(2)
const groups = ref<AdminGroup[]>([])
const groupsLoading = ref(false)
const groupError = ref('')
const selectionNotice = ref('')
const preset = ref<'candy' | 'custom'>('candy')
const loading = ref(true)
const saving = ref(false)
const running = ref(false)
const switchSaving = ref(false)
const notice = ref('')
const errorMessage = ref('')
const visibleEnabled = ref(false)
const scheduleEnabled = ref(false)
const latest = ref<OrangeDowngradeLatest>({ results: [] })
const config = reactive<OrangeDowngradeConfig>({
  group_ids: [],
  model: '',
  reasoning_effort: '',
  append_answer_only: true,
  cron_expression: '0 * * * *',
  concurrency: DEFAULT_CONCURRENCY,
  questions: [{ prompt: CANDY_PROMPT, expected_answer: '21', match_mode: 'integer' }]
})

const selectedGroups = computed(() => groups.value.filter((group) => config.group_ids.includes(group.id)))
const modelOptions = computed(() => [...new Set(selectedGroups.value.flatMap((group) =>
  (group.model_pricing || []).flatMap((entry) => entry.models || [])
))].sort())
const effortOptions = ['low', 'medium', 'high']
const promptLength = computed(() => Array.from(config.questions[0]?.prompt || '').length + (config.append_answer_only ? Array.from(ANSWER_ONLY_SUFFIX).length : 0))
const promptTooLong = computed(() => promptLength.value > 8192)
const concurrencyValid = computed(() => Number.isInteger(config.concurrency) && config.concurrency >= 1 && config.concurrency <= MAX_CONCURRENCY)
const canSave = computed(() => config.group_ids.length > 0 && config.model.trim().length > 0 && (config.questions[0]?.prompt || '').trim().length > 0 && (config.questions[0]?.expected_answer || '').trim().length > 0 && config.cron_expression.trim().length > 0 && !promptTooLong.value && concurrencyValid.value)

// Stored documents written before the field existed carry 0, so normalize on
// read instead of showing an empty concurrency input.
function normalizeConcurrency(value: unknown): number {
  const parsed = Number(value)
  if (!Number.isFinite(parsed) || parsed <= 0) return DEFAULT_CONCURRENCY
  return Math.min(Math.max(Math.round(parsed), 1), MAX_CONCURRENCY)
}

function formatTime(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}
function extractError(error: unknown): string {
  if (error && typeof error === 'object' && 'response' in error) {
    const response = (error as { response?: { data?: { message?: string; error?: string } } }).response
    return response?.data?.message || response?.data?.error || t('orangeDowngradeTest.errors.requestFailed')
  }
  return error instanceof Error ? error.message : t('orangeDowngradeTest.errors.requestFailed')
}

async function loadGroups(): Promise<void> {
  groupsLoading.value = true
  groupError.value = ''
  try {
    const result = await adminAPI.groups.getAll()
    groups.value = result.filter((group) => group.status === 'active' && ['openai', 'anthropic', 'composite'].includes(group.platform))
    const active = new Set(groups.value.map((group) => group.id))
    const retained = config.group_ids.filter((id) => active.has(id))
    if (retained.length !== config.group_ids.length) selectionNotice.value = t('orangeIQTest.groups.selectionChanged')
    config.group_ids = retained
  } catch (error) {
    groupError.value = extractError(error)
  } finally {
    groupsLoading.value = false
  }
}
function updateSelection(ids: number[]): void {
  config.group_ids = ids.slice(0, MAX_GROUPS)
  selectionNotice.value = ''
  if (!config.group_ids.length) config.model = ''
}

function switchPreset(): void {
  if (preset.value === 'candy') {
    config.questions[0].prompt = CANDY_PROMPT
    config.questions[0].expected_answer = '21'
    config.questions[0].match_mode = 'integer'
  } else {
    config.questions[0].prompt = ''
    config.questions[0].expected_answer = ''
    config.questions[0].match_mode = 'integer'
  }
}

async function load(): Promise<void> {
  loading.value = true
  try {
    const [stored, features] = await Promise.all([
      getOrangeDowngradeConfig(),
      getAdminOrangeFeatures()
    ])
    Object.assign(config, stored, {
      concurrency: normalizeConcurrency(stored.concurrency),
      questions: stored.questions?.length ? stored.questions : [{ prompt: CANDY_PROMPT, expected_answer: '21', match_mode: 'integer' as const }]
    })
    preset.value = config.questions[0]?.prompt === CANDY_PROMPT ? 'candy' : 'custom'
    visibleEnabled.value = features.items[ORANGE_FEATURE_KEYS.downgradeTestVisibleEnabled] ?? false
    scheduleEnabled.value = features.items[ORANGE_FEATURE_KEYS.downgradeTestScheduleEnabled] ?? false
    orangeFeatures.apply(features.items)
    step.value = config.group_ids.length ? 2 : 1
    await loadLatest()
  } catch (error) {
    errorMessage.value = extractError(error)
  } finally {
    loading.value = false
  }
}

async function loadLatest(): Promise<void> {
  try {
    latest.value = await getOrangeDowngradeLatestForAdmin()
  } catch (error) {
    errorMessage.value = extractError(error)
  }
}

async function setFeature(key: string, event: Event): Promise<void> {
  if (switchSaving.value) return
  const next = (event.target as HTMLInputElement).checked
  const previous = key === ORANGE_FEATURE_KEYS.downgradeTestVisibleEnabled ? visibleEnabled.value : scheduleEnabled.value
  if (key === ORANGE_FEATURE_KEYS.downgradeTestVisibleEnabled) visibleEnabled.value = next
  else scheduleEnabled.value = next
  switchSaving.value = true
  errorMessage.value = ''
  try {
    const response = await updateAdminOrangeFeatures({ [key]: next })
    orangeFeatures.apply(response.items)
  } catch {
    if (key === ORANGE_FEATURE_KEYS.downgradeTestVisibleEnabled) visibleEnabled.value = previous
    else scheduleEnabled.value = previous
    errorMessage.value = t('orangeDowngradeTest.errors.switchFailed')
  } finally {
    switchSaving.value = false
  }
}

function payload(): OrangeDowngradeConfig {
  return {
    group_ids: [...config.group_ids],
    model: config.model.trim(),
    reasoning_effort: config.reasoning_effort,
    append_answer_only: config.append_answer_only,
    cron_expression: config.cron_expression.trim(),
    concurrency: normalizeConcurrency(config.concurrency),
    questions: config.questions.map((question) => ({ ...question }))
  }
}

async function save(): Promise<boolean> {
  if (!canSave.value) {
    errorMessage.value = t('orangeDowngradeTest.errors.missingConfig')
    return false
  }
  saving.value = true
  errorMessage.value = ''
  notice.value = ''
  try {
    const saved = await saveOrangeDowngradeConfig(payload())
    Object.assign(config, saved, { questions: saved.questions?.length ? saved.questions : config.questions })
    notice.value = t('orangeDowngradeTest.settings.saved')
    return true
  } catch (error) {
    errorMessage.value = extractError(error)
    return false
  } finally {
    saving.value = false
  }
}

let pollTimer: ReturnType<typeof setTimeout> | undefined
let pollAttempts = 0
function stopPolling(): void {
  if (pollTimer) clearTimeout(pollTimer)
  pollTimer = undefined
  pollAttempts = 0
}
async function pollLatest(previousRun?: string): Promise<void> {
  pollTimer = undefined
  if (pollAttempts++ > 100) {
    running.value = false
    notice.value = t('orangeDowngradeTest.errors.runTimeout')
    return
  }
  await loadLatest()
  if (latest.value.last_run_at && latest.value.last_run_at !== previousRun) {
    running.value = false
    notice.value = t('orangeDowngradeTest.settings.runFinished')
    return
  }
  pollTimer = setTimeout(() => { void pollLatest(previousRun) }, 3000)
}

async function startRun(): Promise<void> {
  if (running.value || !canSave.value) {
    errorMessage.value = t('orangeDowngradeTest.errors.missingConfig')
    return
  }
  if (!(await save())) return
  errorMessage.value = ''
  notice.value = ''
  running.value = true
  step.value = 3
  const previousRun = latest.value.last_run_at
  try {
    await runOrangeDowngradeNow()
    void pollLatest(previousRun)
  } catch (error) {
    running.value = false
    errorMessage.value = extractError(error)
  }
}

onMounted(() => {
  void load()
  void loadGroups()
})
onBeforeUnmount(stopPolling)
</script>
