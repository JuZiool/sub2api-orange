<template>
  <AppLayout>
    <main class="space-y-5">
      <header class="border-b border-gray-200 pb-4 dark:border-dark-700">
        <h1 class="text-xl font-semibold text-gray-900 dark:text-white">{{ t('orangeIQTest.title') }}</h1>
        <p class="mt-1 max-w-4xl text-sm text-gray-500 dark:text-gray-400">{{ t('orangeIQTest.description') }}</p>
      </header>

      <nav class="flex flex-wrap gap-2 border-b border-gray-200 pb-3 dark:border-dark-700" role="tablist">
        <button v-for="tab in tabs" :key="tab.id" type="button" role="tab" :aria-selected="step === tab.id" class="btn btn-sm" :class="step === tab.id ? 'btn-primary' : 'btn-secondary'" @click="goStep(tab.id)">
          {{ t(tab.label) }}
        </button>
      </nav>

      <section v-if="step === 1" class="space-y-4">
        <StepGroups :groups="groups" :selected="selectedGroups" :loading="groupsLoading" :error="groupError" @update:selected="updateSelection" @reload="loadGroups" />
        <p v-if="selectionNotice" role="status" class="text-sm text-amber-700 dark:text-amber-400">{{ selectionNotice }}</p>
        <div class="flex flex-wrap items-center justify-between gap-3 border-t border-gray-200 pt-4 dark:border-dark-700">
          <p class="text-sm text-gray-500 dark:text-gray-400">{{ t('orangeIQTest.groups.requestNote') }}</p>
          <button type="button" class="btn btn-primary" :disabled="!selectedGroups.length || running" @click="goStep(2)">{{ t('orangeIQTest.actions.next') }}</button>
        </div>
      </section>

      <section v-else-if="step === 2" class="space-y-5" aria-labelledby="iq-question-heading">
        <div>
          <h2 id="iq-question-heading" class="text-base font-semibold text-gray-900 dark:text-white">{{ t('orangeIQTest.question.title') }}</h2>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('orangeIQTest.question.groupsCount', { count: selectedGroups.length }) }}</p>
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
            <select v-model="matchMode" class="input w-full" :disabled="running">
              <option value="integer">{{ t('orangeIQTest.question.integer') }}</option>
              <option value="text">{{ t('orangeIQTest.question.text') }}</option>
            </select>
          </label>
        </div>

        <label class="block">
          <span class="input-label">{{ t('orangeIQTest.question.prompt') }}</span>
          <textarea v-model="prompt" rows="9" maxlength="8192" class="input w-full font-mono text-sm" :disabled="running" @input="questionDirty = true"></textarea>
          <span class="mt-1 block text-right text-xs" :class="promptTooLong ? 'text-red-600' : 'text-gray-500'">{{ promptLength }} / 8192</span>
        </label>
        <div class="grid gap-4 lg:grid-cols-2">
          <label>
            <span class="input-label">{{ t('orangeIQTest.question.expected') }}</span>
            <input v-model="expectedAnswer" type="text" maxlength="1000" class="input w-full" :disabled="running" @input="questionDirty = true" />
          </label>
          <label>
            <span class="input-label">{{ t('orangeIQTest.question.model') }}</span>
            <select v-model="modelCandidate" class="input w-full" :disabled="running" @change="manualModel = ''">
              <option value="">{{ t('orangeIQTest.question.modelPlaceholder') }}</option>
              <option v-for="model in modelOptions" :key="model" :value="model">{{ model }}</option>
            </select>
          </label>
        </div>
        <div class="grid gap-4 lg:grid-cols-3">
          <label class="min-w-0">
            <span class="input-label">{{ t('orangeIQTest.question.model') }} · {{ t('orangeIQTest.question.unverified') }}</span>
            <input v-model="manualModel" type="text" maxlength="200" class="input w-full" :placeholder="t('orangeIQTest.question.modelPlaceholder')" :disabled="running" @input="modelCandidate = ''" />
          </label>
          <label>
            <span class="input-label">{{ t('orangeIQTest.question.effort') }}</span>
            <select v-model="reasoningEffort" class="input w-full" :disabled="running">
              <option value="">{{ t('orangeIQTest.question.effortDefault') }}</option>
              <option v-for="effort in effortOptions" :key="effort" :value="effort">{{ effort }}</option>
            </select>
          </label>
          <label>
            <span class="input-label">{{ t('orangeIQTest.question.concurrency') }}</span>
            <select v-model.number="concurrency" class="input w-full" :disabled="running">
              <option v-for="value in concurrencyOptions" :key="value" :value="value">{{ value }}</option>
            </select>
          </label>
        </div>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('orangeIQTest.question.modelSource') }}</p>
        <label class="flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
          <input v-model="appendAnswerOnly" type="checkbox" :disabled="running" />
          <span>{{ t('orangeIQTest.question.append') }}</span>
        </label>
        <details class="border-y border-gray-200 py-3 dark:border-dark-700">
          <summary class="cursor-pointer text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('orangeIQTest.question.actualPrompt') }}</summary>
          <pre class="mt-3 max-h-72 overflow-auto whitespace-pre-wrap break-words rounded bg-gray-50 p-3 text-sm text-gray-800 dark:bg-dark-800 dark:text-gray-200">{{ actualPrompt }}</pre>
        </details>
        <div class="flex flex-wrap items-center justify-between gap-3 border-t border-gray-200 pt-4 dark:border-dark-700">
          <span class="text-sm text-gray-500 dark:text-gray-400">{{ t('orangeIQTest.question.groupsCount', { count: selectedGroups.length }) }}</span>
          <div class="flex gap-2">
            <button type="button" class="btn btn-secondary" :disabled="running" @click="goStep(1)">{{ t('orangeIQTest.actions.previous') }}</button>
            <button type="button" class="btn btn-primary" :disabled="!canStart || running" @click="startRun">{{ t('orangeIQTest.actions.start') }}</button>
          </div>
        </div>
      </section>

      <section v-else class="space-y-4" aria-labelledby="iq-results-heading">
        <div class="flex flex-wrap items-end justify-between gap-3">
          <div>
            <h2 id="iq-results-heading" class="text-base font-semibold text-gray-900 dark:text-white">{{ t('orangeIQTest.results.title') }}</h2>
            <p class="mt-1 text-sm text-gray-500">{{ t('orangeIQTest.results.progress', { done: finishedCount, total: attempts.length }) }}</p>
          </div>
          <div class="flex flex-wrap gap-2">
            <select v-model="verdictFilter" class="input input-sm" :aria-label="t('orangeIQTest.results.filter')">
              <option value="">{{ t('orangeIQTest.actions.allResults') }}</option>
              <option value="correct">{{ t('orangeIQTest.results.correctVerdict') }}</option>
              <option value="incorrect">{{ t('orangeIQTest.results.incorrectVerdict') }}</option>
              <option value="unknown">{{ t('orangeIQTest.results.unknownVerdict') }}</option>
            </select>
            <button v-if="running" type="button" class="btn btn-danger btn-sm" @click="stopRun">{{ t('orangeIQTest.actions.stop') }}</button>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="running || !canStart" @click="startRun">{{ t('orangeIQTest.actions.start') }}</button>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="!attempts.some((row) => row.result?.answer_text)" @click="exportResults">{{ t('orangeIQTest.actions.export') }}</button>
          </div>
        </div>
        <div class="grid gap-3 border-y border-gray-200 py-3 text-sm sm:grid-cols-4 dark:border-dark-700">
          <span>{{ t('orangeIQTest.results.correct', { count: verdictCounts.correct }) }}</span>
          <span>{{ t('orangeIQTest.results.incorrect', { count: verdictCounts.incorrect }) }}</span>
          <span>{{ t('orangeIQTest.results.unknown', { count: verdictCounts.unknown }) }}</span>
          <span>{{ t('orangeIQTest.results.canceled', { count: verdictCounts.canceled }) }}</span>
        </div>
        <p role="status" aria-live="polite" class="min-h-5 text-sm text-emerald-700 dark:text-emerald-400">{{ notice }}</p>
        <div class="overflow-x-auto border-y border-gray-200 dark:border-dark-700">
          <table class="w-full min-w-[1260px] text-left text-sm">
            <thead class="bg-gray-50 text-xs uppercase text-gray-500 dark:bg-dark-800 dark:text-gray-400">
              <tr>
                <th class="px-3 py-2">{{ t('orangeIQTest.results.group') }}</th>
                <th class="px-3 py-2">{{ t('orangeIQTest.results.account') }}</th>
                <th class="px-3 py-2">{{ t('orangeIQTest.results.model') }}</th>
                <th class="px-3 py-2">{{ t('orangeIQTest.results.status') }}</th>
                <th class="px-3 py-2">{{ t('orangeIQTest.results.verdict') }}</th>
                <th class="px-3 py-2">{{ t('orangeIQTest.results.answer') }}</th>
                <th class="px-3 py-2">{{ t('orangeIQTest.results.elapsed') }}</th>
                <th class="px-3 py-2">{{ t('orangeIQTest.results.response') }}</th>
                <th class="px-3 py-2"></th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <tr v-for="row in visibleAttempts" :key="row.key" class="align-top">
                <td class="px-3 py-3">
                  <div class="font-medium text-gray-900 dark:text-white">{{ row.groupName }}</div>
                  <div class="text-xs text-gray-500">#{{ row.groupId }} · {{ row.groupPlatform }}</div>
                </td>
                <td class="px-3 py-3">
                  <div class="font-medium text-gray-900 dark:text-white">{{ row.result?.account_name || '—' }}</div>
                  <div v-if="row.result?.account_id" class="text-xs text-gray-500">#{{ row.result.account_id }} · {{ row.result.account_platform }} · {{ row.result.account_type }}</div>
                </td>
                <td class="px-3 py-3">
                  <div>{{ row.result?.requested_model || runSnapshot?.model || '—' }}</div>
                  <div class="text-xs text-gray-500">{{ row.result?.sent_model || '—' }}</div>
                  <div v-if="row.result?.reported_model" class="mt-1 text-xs text-gray-500">{{ t('orangeIQTest.results.reportedModel') }}: {{ row.result.reported_model }}</div>
                  <div class="mt-1 text-xs text-gray-500">{{ row.result?.requested_reasoning_effort || '—' }} / {{ row.result?.sent_reasoning_effort || '—' }}</div>
                  <div v-if="row.result" class="mt-1 text-xs text-gray-500">{{ t('orangeIQTest.results.attemptCount') }}: {{ row.result.attempt_count }}</div>
                </td>
                <td class="px-3 py-3">{{ statusLabel(row) }}</td>
                <td class="px-3 py-3" :class="verdictClass(row.result?.verdict)">{{ verdictLabel(row.result?.verdict) }}</td>
                <td class="px-3 py-3">{{ row.result?.extracted_answer || '—' }} / {{ row.result?.expected_answer || runSnapshot?.expectedAnswer || '—' }}</td>
                <td class="px-3 py-3">{{ row.result?.latency_ms ? `${(row.result.latency_ms / 1000).toFixed(1)} s` : '—' }}</td>
                <td class="max-w-[420px] px-3 py-3">
                  <details v-if="row.result?.answer_text">
                    <summary class="cursor-pointer text-primary-700 dark:text-primary-300">{{ t('orangeIQTest.results.showRaw') }}</summary>
                    <pre class="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-words rounded bg-gray-50 p-3 text-xs dark:bg-dark-800">{{ row.result.answer_text }}</pre>
                    <p class="mt-2 text-xs text-gray-500">{{ row.result.error_message || row.result.judgment_reason || '' }}</p>
                  </details>
                  <span v-else class="text-gray-400">{{ row.error || row.result?.error_message || t('orangeIQTest.results.noAnswer') }}</span>
                </td>
                <td class="px-3 py-3">
                  <button type="button" class="btn btn-secondary btn-sm" :disabled="running" @click="retryOne(row.groupId)">{{ t('orangeIQTest.actions.retry') }}</button>
                  <button v-if="row.result?.answer_text" type="button" class="btn btn-ghost btn-sm ml-1" @click="copyAnswer(row.result.answer_text)">{{ t('orangeIQTest.actions.copy') }}</button>
                </td>
              </tr>
              <tr v-if="!attempts.length"><td colspan="9" class="px-3 py-10 text-center text-sm text-gray-500">{{ t('orangeIQTest.results.empty') }}</td></tr>
            </tbody>
          </table>
        </div>
        <div class="flex justify-between gap-3 border-t border-gray-200 pt-4 dark:border-dark-700">
          <button type="button" class="btn btn-secondary" @click="goStep(2)">{{ t('orangeIQTest.actions.previous') }}</button>
          <button type="button" class="btn btn-secondary" :disabled="running || !canStart" @click="rerunSelected">{{ t('orangeIQTest.actions.start') }}</button>
        </div>
      </section>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import { runOrangeIQTest, type OrangeIQTestResult } from '@/api/orange'
import type { AdminGroup } from '@/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAuthStore } from '@/stores/auth'
import StepGroups from './StepGroups.vue'

const MAX_GROUPS = 50
const DEFAULT_CONCURRENCY = 2
const MAX_CONCURRENCY = 5
const concurrencyOptions = [1, 2, 3, 4, 5]
const CANDY_PROMPT = '在一个黑色的袋子里放有三种口味的糖果，每种糖果有两种不同的形状（圆形和五角星形，不同的形状靠手感可以分辨）。现已知不同口味的糖和不同形状的数量统计如下表。参赛者需要在活动前决定摸出的糖果数目，那么，最少取出多少个糖果才能保证手中同时拥有不同形状的苹果味和桃子味的糖？（同时手中有圆形苹果味匹配五角星桃子味糖果，或者有圆形桃子味匹配五角星苹果味糖果都满足要求）\n\n| 形状 | 苹果味 | 桃子味 | 西瓜味 |\n| --- | ---: | ---: | ---: |\n| 圆形 | 7 | 9 | 8 |\n| 五角星形 | 7 | 6 | 4'
const ANSWER_ONLY_SUFFIX = '\n\n只输出最终答案，不要解释。'

type Step = 1 | 2 | 3
type RowState = 'queued' | 'running' | 'done' | 'failed' | 'canceled'
type MatchMode = 'integer' | 'text'
interface IQAttempt {
  key: string
  groupId: number
  groupName: string
  groupPlatform: string
  state: RowState
  result?: OrangeIQTestResult
  error?: string
}
interface RunSnapshot {
  model: string
  effort: string
  prompt: string
  expectedAnswer: string
  matchMode: MatchMode
  appendAnswerOnly: boolean
  concurrency: number
}

const { t } = useI18n()
const auth = useAuthStore()
const tabs = [
  { id: 1 as const, label: 'orangeIQTest.tabs.groups' },
  { id: 2 as const, label: 'orangeIQTest.tabs.question' },
  { id: 3 as const, label: 'orangeIQTest.tabs.results' }
]
const step = ref<Step>(1)
const groups = ref<AdminGroup[]>([])
const selectedById = ref(new Map<number, AdminGroup>())
const groupsLoading = ref(false)
const groupError = ref('')
const selectionNotice = ref('')
const preset = ref<'candy' | 'custom'>('candy')
const prompt = ref(CANDY_PROMPT)
const expectedAnswer = ref('21')
const matchMode = ref<MatchMode>('integer')
const appendAnswerOnly = ref(true)
const modelCandidate = ref('')
const manualModel = ref('')
const reasoningEffort = ref('')
const concurrency = ref(DEFAULT_CONCURRENCY)
const questionDirty = ref(false)
const attempts = ref<IQAttempt[]>([])
const running = ref(false)
const stopping = ref(false)
const verdictFilter = ref('')
const notice = ref('')
const runSnapshot = ref<RunSnapshot | null>(null)
const controllers = new Map<string, AbortController>()
let attemptId = 0
let persistReady = false
let restoredGroupIds: number[] | null = null

const selectedGroups = computed(() => [...selectedById.value.values()])
const modelOptions = computed(() => [...new Set(selectedGroups.value.flatMap((group) =>
  (group.model_pricing || []).flatMap((entry) => entry.models || [])
))].sort())
const activeModel = computed(() => manualModel.value.trim() || modelCandidate.value.trim())
const effortOptions = computed(() => ['low', 'medium', 'high'])
const promptLength = computed(() => Array.from(prompt.value + (appendAnswerOnly.value ? ANSWER_ONLY_SUFFIX : '')).length)
const promptTooLong = computed(() => promptLength.value > 8192)
const actualPrompt = computed(() => prompt.value.trim() + (appendAnswerOnly.value ? ANSWER_ONLY_SUFFIX : ''))
const canStart = computed(() => selectedGroups.value.length > 0 && selectedGroups.value.length <= MAX_GROUPS && activeModel.value.length > 0 && prompt.value.trim().length > 0 && expectedAnswer.value.trim().length > 0 && !promptTooLong.value)
const visibleAttempts = computed(() => verdictFilter.value ? attempts.value.filter((row) => row.result?.verdict === verdictFilter.value) : attempts.value)
const finishedCount = computed(() => attempts.value.filter((row) => ['done', 'failed', 'canceled'].includes(row.state)).length)
const verdictCounts = computed(() => ({
  correct: attempts.value.filter((row) => row.result?.verdict === 'correct').length,
  incorrect: attempts.value.filter((row) => row.result?.verdict === 'incorrect').length,
  unknown: attempts.value.filter((row) => row.result?.verdict === 'unknown').length,
  canceled: attempts.value.filter((row) => row.state === 'canceled').length
}))

function draftKey(): string { return `orange.iqTest.draft.v2.${auth.user?.id ?? 'admin'}` }
function saveDraft(): void {
  if (!persistReady || restoredGroupIds !== null) return
  try {
    localStorage.setItem(draftKey(), JSON.stringify({ version: 2, preset: preset.value, prompt: prompt.value, expectedAnswer: expectedAnswer.value, matchMode: matchMode.value, appendAnswerOnly: appendAnswerOnly.value, modelCandidate: modelCandidate.value, manualModel: manualModel.value, reasoningEffort: reasoningEffort.value, concurrency: concurrency.value, selectedGroupIds: [...selectedById.value.keys()] }))
  } catch { /* Local draft storage is optional. */ }
}
watch([preset, prompt, expectedAnswer, matchMode, appendAnswerOnly, modelCandidate, manualModel, reasoningEffort, concurrency, selectedById], saveDraft)

async function loadGroups(): Promise<void> {
  groupsLoading.value = true
  groupError.value = ''
  try {
    const result = await adminAPI.groups.getAll()
    groups.value = result.filter((group) => group.status === 'active' && ['openai', 'anthropic', 'composite'].includes(group.platform))
    const active = new Map(groups.value.map((group) => [group.id, group]))
    const sourceIds = restoredGroupIds ?? [...selectedById.value.keys()]
    const retained = new Map<number, AdminGroup>()
    for (const id of sourceIds) {
      const group = active.get(id)
      if (group) retained.set(id, group)
    }
    if (retained.size !== sourceIds.length) selectionNotice.value = t('orangeIQTest.groups.selectionChanged')
    selectedById.value = retained
    restoredGroupIds = null
  } catch (error) {
    groupError.value = extractError(error)
  } finally {
    groupsLoading.value = false
  }
}
function updateSelection(ids: number[]): void {
  const byId = new Map(groups.value.map((group) => [group.id, group]))
  selectedById.value = new Map(ids.slice(0, MAX_GROUPS).flatMap((id) => {
    const group = byId.get(id)
    return group ? [[id, group] as const] : []
  }))
  selectionNotice.value = ''
  if (!selectedById.value.size) {
    modelCandidate.value = ''
    manualModel.value = ''
  } else if (modelCandidate.value && !modelOptions.value.includes(modelCandidate.value)) {
    modelCandidate.value = ''
  }
}

async function goStep(target: Step): Promise<void> {
  if (target >= 2 && selectedGroups.value.length === 0) {
    selectionNotice.value = t('orangeIQTest.question.noGroup')
    step.value = 1
    return
  }
  step.value = target
}
function switchPreset(): void {
  if (questionDirty.value && !window.confirm(t('orangeIQTest.question.dirtyPreset'))) {
    preset.value = preset.value === 'candy' ? 'custom' : 'candy'
    return
  }
  prompt.value = preset.value === 'candy' ? CANDY_PROMPT : ''
  expectedAnswer.value = preset.value === 'candy' ? '21' : ''
  matchMode.value = 'integer'
  questionDirty.value = false
}
function makeAttempt(group: AdminGroup): IQAttempt {
  return { key: `${group.id}-${++attemptId}`, groupId: group.id, groupName: group.name, groupPlatform: group.platform, state: 'queued' }
}
function clampConcurrency(value: number): number {
  if (!Number.isFinite(value)) return DEFAULT_CONCURRENCY
  return Math.max(1, Math.min(MAX_CONCURRENCY, Math.round(value)))
}
function currentSnapshot(): RunSnapshot {
  return Object.freeze({ model: activeModel.value, effort: reasoningEffort.value, prompt: prompt.value.trim(), expectedAnswer: expectedAnswer.value.trim(), matchMode: matchMode.value, appendAnswerOnly: appendAnswerOnly.value, concurrency: clampConcurrency(concurrency.value) })
}
async function startRun(): Promise<void> {
  if (running.value || !canStart.value) return
  const snapshot = currentSnapshot()
  runSnapshot.value = snapshot
  await executeGroups(selectedGroups.value, snapshot)
}
async function executeGroups(targets: AdminGroup[], snapshot: RunSnapshot): Promise<void> {
  if (running.value || !targets.length) return
  step.value = 3
  running.value = true
  stopping.value = false
  notice.value = ''
  const batch = targets.map(makeAttempt)
  attempts.value.push(...batch)
  const queue = batch.slice()
  await Promise.all(Array.from({ length: Math.min(snapshot.concurrency, queue.length) }, () => worker(queue, snapshot)))
  running.value = false
  stopping.value = false
}
async function worker(queue: IQAttempt[], snapshot: RunSnapshot): Promise<void> {
  while (queue.length && !stopping.value) {
    const row = queue.shift()
    if (!row) return
    await runAttempt(row, snapshot)
  }
  if (stopping.value) for (const row of queue) row.state = 'canceled'
}
async function runAttempt(row: IQAttempt, snapshot: RunSnapshot): Promise<void> {
  row.state = 'running'
  const controller = new AbortController()
  controllers.set(row.key, controller)
  try {
    row.result = await runOrangeIQTest({ group_id: row.groupId, model: snapshot.model, reasoning_effort: snapshot.effort || undefined, prompt: snapshot.prompt, expected_answer: snapshot.expectedAnswer, match_mode: snapshot.matchMode, append_answer_only: snapshot.appendAnswerOnly }, { signal: controller.signal })
    row.state = row.result.status === 'completed' ? 'done' : row.result.status === 'cancelled' ? 'canceled' : 'failed'
  } catch (error) {
    row.state = controller.signal.aborted ? 'canceled' : 'failed'
    row.error = controller.signal.aborted ? t('orangeIQTest.errors.canceled') : extractError(error)
  } finally {
    controllers.delete(row.key)
  }
}
function stopRun(): void {
  stopping.value = true
  for (const controller of controllers.values()) controller.abort()
  for (const row of attempts.value) if (row.state === 'queued') row.state = 'canceled'
}
async function retryOne(groupId: number): Promise<void> {
  if (running.value || !canStart.value) return
  const group = groups.value.find((item) => item.id === groupId) || selectedById.value.get(groupId)
  if (!group) return
  const snapshot = currentSnapshot()
  runSnapshot.value = snapshot
  await executeGroups([group], snapshot)
}
async function rerunSelected(): Promise<void> {
  if (!canStart.value) { await goStep(2); return }
  await startRun()
}
function statusLabel(row: IQAttempt): string {
  const key = row.state === 'done' ? 'completed' : row.state === 'failed' ? 'failed' : row.state === 'canceled' ? 'cancelled' : row.state === 'running' ? 'running' : 'queued'
  return t(`orangeIQTest.results.${key}`)
}
function verdictLabel(verdict?: string): string {
  if (verdict === 'correct') return t('orangeIQTest.results.correctVerdict')
  if (verdict === 'incorrect') return t('orangeIQTest.results.incorrectVerdict')
  return t('orangeIQTest.results.unknownVerdict')
}
function verdictClass(verdict?: string): string {
  if (verdict === 'correct') return 'font-semibold text-emerald-700 dark:text-emerald-400'
  if (verdict === 'incorrect') return 'font-semibold text-red-700 dark:text-red-400'
  return 'font-semibold text-gray-600 dark:text-gray-300'
}
async function copyAnswer(value: string): Promise<void> {
  try { await navigator.clipboard.writeText(value); notice.value = t('orangeIQTest.results.copied') }
  catch { notice.value = t('orangeIQTest.results.copiedFailed') }
}
function exportResults(): void {
  const payload = {
    exported_at: new Date().toISOString(),
    parameters: runSnapshot.value ? { model: runSnapshot.value.model, reasoning_effort: runSnapshot.value.effort || null, expected_answer: runSnapshot.value.expectedAnswer, match_mode: runSnapshot.value.matchMode } : null,
    results: attempts.value.map((row) => ({ group_id: row.groupId, group_name: row.groupName, group_platform: row.groupPlatform, state: row.state, ...row.result, error: row.error }))
  }
  const url = URL.createObjectURL(new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.download = `orange-iq-test-${new Date().toISOString().replace(/[:.]/g, '-')}.json`
  link.click()
  URL.revokeObjectURL(url)
}
function extractError(error: unknown): string {
  if (error && typeof error === 'object' && 'response' in error) {
    const response = (error as { response?: { data?: { message?: string; error?: string } } }).response
    return response?.data?.message || response?.data?.error || t('orangeIQTest.errors.requestFailed')
  }
  return error instanceof Error ? error.message : t('orangeIQTest.errors.requestFailed')
}
onMounted(() => {
  try {
    const saved = JSON.parse(localStorage.getItem(draftKey()) || 'null') as Record<string, unknown> | null
    if (saved?.version === 2) {
      if (Array.isArray(saved.selectedGroupIds)) {
        restoredGroupIds = [...new Set(saved.selectedGroupIds.filter((id: unknown): id is number => typeof id === 'number' && Number.isSafeInteger(id) && id > 0))].slice(0, MAX_GROUPS)
      }
      if (saved.preset === 'candy' || saved.preset === 'custom') preset.value = saved.preset
      if (typeof saved.prompt === 'string') prompt.value = saved.prompt
      if (typeof saved.expectedAnswer === 'string') expectedAnswer.value = saved.expectedAnswer
      if (saved.matchMode === 'integer' || saved.matchMode === 'text') matchMode.value = saved.matchMode
      if (typeof saved.appendAnswerOnly === 'boolean') appendAnswerOnly.value = saved.appendAnswerOnly
      if (typeof saved.modelCandidate === 'string') modelCandidate.value = saved.modelCandidate
      if (typeof saved.manualModel === 'string') manualModel.value = saved.manualModel
      if (typeof saved.reasoningEffort === 'string') reasoningEffort.value = saved.reasoningEffort
      if (typeof saved.concurrency === 'number') concurrency.value = clampConcurrency(saved.concurrency)
    }
  } catch { /* Ignore invalid local drafts. */ }
  persistReady = true
  void loadGroups()
})
onBeforeRouteLeave(() => {
  if (!running.value) return true
  if (!window.confirm(t('orangeIQTest.actions.stop'))) return false
  stopRun()
  return true
})
</script>
