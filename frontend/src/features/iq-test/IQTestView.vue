<template>
  <AppLayout>
    <main class="space-y-5">
      <header class="border-b border-gray-200 pb-4 dark:border-dark-700">
        <h1 class="text-xl font-semibold text-gray-900 dark:text-white">{{ t('orangeIQTest.title') }}</h1>
        <p class="mt-1 max-w-4xl text-sm text-gray-500 dark:text-gray-400">{{ t('orangeIQTest.description') }}</p>
      </header>

      <nav class="flex flex-wrap gap-2 border-b border-gray-200 pb-3 dark:border-dark-700" role="tablist">
        <button
          v-for="tab in tabs"
          :key="tab.id"
          type="button"
          role="tab"
          :aria-selected="step === tab.id"
          class="btn btn-sm"
          :class="step === tab.id ? 'btn-primary' : 'btn-secondary'"
          @click="goStep(tab.id)"
        >{{ t(tab.label) }}</button>
      </nav>

      <section v-if="step === 1" class="space-y-4" aria-labelledby="iq-account-heading">
        <div class="flex flex-wrap items-end justify-between gap-3">
          <div>
            <h2 id="iq-account-heading" class="text-base font-semibold text-gray-900 dark:text-white">{{ t('orangeIQTest.account.title') }}</h2>
            <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('orangeIQTest.account.description') }}</p>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-sm font-medium text-gray-600 dark:text-gray-300">{{ t('orangeIQTest.account.selected', { count: selectedAccounts.length }) }}</span>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="!selectedAccounts.length || running || capabilitiesLoading" @click="clearSelection">
              {{ t('orangeIQTest.actions.clear') }}
            </button>
          </div>
        </div>

        <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
          <label class="min-w-0">
            <span class="input-label">{{ t('orangeIQTest.account.search') }}</span>
            <input v-model="search" class="input w-full" type="search" maxlength="100" @keydown.enter.prevent="loadAccounts(1)" />
          </label>
          <label>
            <span class="input-label">{{ t('orangeIQTest.account.platform') }}</span>
            <select v-model="platformFilter" class="input w-full" @change="loadAccounts(1)">
              <option value="">{{ t('orangeIQTest.account.allPlatforms') }}</option>
              <option value="openai">OpenAI</option>
              <option value="anthropic">Anthropic</option>
            </select>
          </label>
          <label>
            <span class="input-label">{{ t('orangeIQTest.account.type') }}</span>
            <select v-model="typeFilter" class="input w-full" @change="loadAccounts(1)">
              <option value="">{{ t('orangeIQTest.account.allTypes') }}</option>
              <option value="oauth">OAuth</option>
              <option value="apikey">API Key</option>
            </select>
          </label>
          <label>
            <span class="input-label">{{ t('orangeIQTest.account.groupFilter') }}</span>
            <input v-model="groupFilter" class="input w-full" type="number" min="1" @keydown.enter.prevent="loadAccounts(1)" />
          </label>
          <div class="flex items-end justify-end gap-2">
            <button type="button" class="btn btn-secondary btn-sm" :disabled="accountsLoading" @click="loadAccounts(page)">
              {{ t('orangeIQTest.actions.refresh') }}
            </button>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="accountsLoading || capabilitiesLoading || !accounts.length" @click="toggleCurrentPage">
              {{ pageSelected ? t('orangeIQTest.actions.clearPage') : t('orangeIQTest.actions.selectPage') }}
            </button>
          </div>
        </div>

        <p v-if="accountError" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ accountError }}</p>
        <div v-if="accountsLoading" class="py-10 text-center text-sm text-gray-500">{{ t('orangeIQTest.account.loading') }}</div>
        <div v-else class="overflow-x-auto border-y border-gray-200 dark:border-dark-700">
          <table class="w-full min-w-[760px] text-left text-sm">
            <thead class="bg-gray-50 text-xs uppercase text-gray-500 dark:bg-dark-800 dark:text-gray-400">
              <tr>
                <th class="w-10 px-3 py-2"></th>
                <th class="px-3 py-2">{{ t('orangeIQTest.account.name') }}</th>
                <th class="px-3 py-2">{{ t('orangeIQTest.account.platform') }}</th>
                <th class="px-3 py-2">{{ t('orangeIQTest.account.type') }}</th>
                <th class="px-3 py-2">{{ t('orangeIQTest.account.status') }}</th>
                <th class="px-3 py-2">{{ t('orangeIQTest.account.groups') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <tr v-for="account in accounts" :key="account.id" class="hover:bg-gray-50 dark:hover:bg-dark-800/60">
                <td class="px-3 py-2.5">
                  <input
                    type="checkbox"
                    :checked="selectedById.has(account.id)"
                    :disabled="running || capabilitiesLoading || !selectable(account) || (!selectedById.has(account.id) && selectedAccounts.length >= MAX_ACCOUNTS) || platformConflict(account)"
                    :aria-label="`${account.name} (${account.id})`"
                    @change="toggleAccount(account)"
                  />
                </td>
                <td class="px-3 py-2.5">
                  <span class="font-medium text-gray-900 dark:text-white">{{ account.name }}</span>
                  <span class="ml-2 text-xs text-gray-500">#{{ account.id }}</span>
                  <span v-if="!selectable(account)" class="ml-2 text-xs text-amber-700 dark:text-amber-400">{{ t('orangeIQTest.account.noSelectable') }}</span>
                </td>
                <td class="px-3 py-2.5">{{ account.platform }}</td>
                <td class="px-3 py-2.5">{{ account.type }}</td>
                <td class="px-3 py-2.5">{{ account.status }}</td>
                <td class="px-3 py-2.5 text-gray-500">{{ account.group_ids?.join(', ') || '—' }}</td>
              </tr>
              <tr v-if="accounts.length === 0">
                <td colspan="6" class="px-3 py-10 text-center text-sm text-gray-500">{{ t('orangeIQTest.account.empty') }}</td>
              </tr>
            </tbody>
          </table>
        </div>

        <div class="flex items-center justify-between gap-3 text-sm text-gray-500">
          <span>{{ t('orangeIQTest.account.page', { page, pages: pages || 1 }) }}</span>
          <div class="flex gap-2">
            <button type="button" class="btn btn-secondary btn-sm" :disabled="page <= 1 || accountsLoading" @click="loadAccounts(page - 1)">{{ t('orangeIQTest.account.previous') }}</button>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="page >= pages || accountsLoading" @click="loadAccounts(page + 1)">{{ t('orangeIQTest.account.next') }}</button>
          </div>
        </div>

        <div v-if="selectedAccounts.length" class="border-t border-gray-200 pt-4 dark:border-dark-700">
          <h3 class="text-sm font-semibold text-gray-800 dark:text-gray-200">{{ t('orangeIQTest.account.selected', { count: selectedAccounts.length }) }}</h3>
          <ul class="mt-2 flex flex-wrap gap-x-4 gap-y-2">
            <li v-for="account in selectedAccounts" :key="account.id" class="flex max-w-full items-center gap-2 text-sm">
              <span class="truncate text-gray-700 dark:text-gray-300">{{ account.name }} <span class="text-gray-400">#{{ account.id }}</span></span>
              <button type="button" class="text-xs text-red-600 hover:underline" :disabled="running || capabilitiesLoading" @click="removeAccount(account.id)">{{ t('orangeIQTest.actions.remove') }}</button>
            </li>
          </ul>
        </div>
        <p v-if="selectionNotice" role="status" class="text-sm text-amber-700 dark:text-amber-400">{{ selectionNotice }}</p>
        <div class="flex justify-end border-t border-gray-200 pt-4 dark:border-dark-700">
          <button type="button" class="btn btn-primary" :disabled="!selectedAccounts.length || running" @click="goStep(2)">{{ t('orangeIQTest.actions.next') }}</button>
        </div>
      </section>

      <section v-else-if="step === 2" class="space-y-5" aria-labelledby="iq-question-heading">
        <div>
          <h2 id="iq-question-heading" class="text-base font-semibold text-gray-900 dark:text-white">{{ t('orangeIQTest.question.title') }}</h2>
          <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('orangeIQTest.question.accountsCount', { count: selectedAccounts.length }) }}</p>
        </div>
        <div v-if="capabilityError" role="alert" class="flex flex-wrap items-center justify-between gap-2 text-sm text-amber-700 dark:text-amber-400">
          <span>{{ capabilityError }}</span>
          <button type="button" class="btn btn-secondary btn-sm" :disabled="capabilitiesLoading || running" @click="loadCapabilities">{{ t('orangeIQTest.actions.refresh') }}</button>
        </div>
        <div v-if="capabilitiesLoading" class="flex items-center gap-2 text-sm text-gray-500">{{ t('orangeIQTest.question.loadingModels') }}</div>
        <div v-else-if="unsupportedAccounts.length" role="alert" class="text-sm text-red-600 dark:text-red-400">
          {{ unsupportedAccounts.map((item) => `${item.account_name} (#${item.account_id}): ${item.reason || t('orangeIQTest.account.noSelectable')}`).join('；') }}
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
              <option v-for="model in commonModels" :key="model.id" :value="model.id">{{ model.display_name }} ({{ model.id }})</option>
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
              <option :value="1">1</option><option :value="2">2</option><option :value="3">3</option>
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
          <span class="text-sm text-gray-500 dark:text-gray-400">{{ t('orangeIQTest.question.accountsCount', { count: selectedAccounts.length }) }}</span>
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
            <button type="button" class="btn btn-secondary btn-sm" :disabled="running || !selectedAccounts.length" @click="startRun">{{ t('orangeIQTest.actions.start') }}</button>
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
          <table class="w-full min-w-[1180px] text-left text-sm">
            <thead class="bg-gray-50 text-xs uppercase text-gray-500 dark:bg-dark-800 dark:text-gray-400">
              <tr>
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
                  <div class="font-medium text-gray-900 dark:text-white">{{ row.accountName }}</div>
                  <div class="text-xs text-gray-500">#{{ row.accountId }} · {{ row.platform }}</div>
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
                    <p class="mt-2 text-xs text-gray-500">{{ row.result.judgment_reason || row.result.error_message || '' }}</p>
                  </details>
                  <span v-else class="text-gray-400">{{ row.error || row.result?.error_message || t('orangeIQTest.results.noAnswer') }}</span>
                </td>
                <td class="px-3 py-3">
                  <button type="button" class="btn btn-secondary btn-sm" :disabled="running" @click="retryOne(row.accountId)">{{ t('orangeIQTest.actions.retry') }}</button>
                  <button v-if="row.result?.answer_text" type="button" class="btn btn-ghost btn-sm ml-1" @click="copyAnswer(row.result.answer_text)">{{ t('orangeIQTest.actions.copy') }}</button>
                </td>
              </tr>
              <tr v-if="visibleAttempts.length === 0">
                <td colspan="8" class="px-3 py-12 text-center text-sm text-gray-500">{{ t('orangeIQTest.results.empty') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('orangeIQTest.results.judgingNote') }}</p>
        <div class="flex flex-wrap justify-between gap-2 border-t border-gray-200 pt-4 dark:border-dark-700">
          <button type="button" class="btn btn-secondary" @click="goStep(2)">{{ t('orangeIQTest.actions.previous') }}</button>
          <button type="button" class="btn btn-secondary" :disabled="running || !selectedAccounts.length" @click="rerunSelected">{{ t('orangeIQTest.actions.start') }}</button>
        </div>
      </section>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import {
  getOrangeIQTestCapabilities,
  runOrangeIQTest,
  type OrangeIQCapabilities,
  type OrangeIQModel,
  type OrangeIQTestResult
} from '@/api/orange'
import type { AccountListItem } from '@/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAuthStore } from '@/stores/auth'

const MAX_ACCOUNTS = 50
const DEFAULT_CONCURRENCY = 2
const CANDY_PROMPT = '在一个黑色的袋子里放有三种口味的糖果，每种糖果有两种不同的形状（圆形和五角星形，不同的形状靠手感可以分辨）。现已知不同口味的糖和不同形状的数量统计如下表。参赛者需要在活动前决定摸出的糖果数目，那么，最少取出多少个糖果才能保证手中同时拥有不同形状的苹果味和桃子味的糖？（同时手中有圆形苹果味匹配五角星桃子味糖果，或者有圆形桃子味匹配五角星苹果味糖果都满足要求）\n\n| 形状 | 苹果味 | 桃子味 | 西瓜味 |\n| --- | ---: | ---: | ---: |\n| 圆形 | 7 | 9 | 8 |\n| 五角星形 | 7 | 6 | 4'
const ANSWER_ONLY_SUFFIX = '\n\n只输出最终答案，不要解释。'

type Step = 1 | 2 | 3
type RowState = 'queued' | 'running' | 'done' | 'failed' | 'canceled'
type MatchMode = 'integer' | 'text'
interface IQAttempt {
  key: string
  accountId: number
  accountName: string
  platform: string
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
  { id: 1 as const, label: 'orangeIQTest.tabs.accounts' },
  { id: 2 as const, label: 'orangeIQTest.tabs.question' },
  { id: 3 as const, label: 'orangeIQTest.tabs.results' }
]
const step = ref<Step>(1)
const accounts = ref<AccountListItem[]>([])
const selectedById = ref(new Map<number, AccountListItem>())
const accountsLoading = ref(false)
const accountError = ref('')
const selectionNotice = ref('')
const search = ref('')
const platformFilter = ref('')
const typeFilter = ref('')
const groupFilter = ref('')
const page = ref(1)
const pages = ref(1)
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
const capabilities = ref<OrangeIQCapabilities[]>([])
const capabilitiesLoading = ref(false)
const capabilityError = ref('')
const attempts = ref<IQAttempt[]>([])
const running = ref(false)
const stopping = ref(false)
const verdictFilter = ref('')
const notice = ref('')
const runSnapshot = ref<RunSnapshot | null>(null)
const controllers = new Map<string, AbortController>()
let attemptId = 0
let selectionController: AbortController | null = null
let persistReady = false

const selectedAccounts = computed(() => [...selectedById.value.values()])
const pageSelected = computed(() => accounts.value.length > 0 && accounts.value.every((account) => selectedById.value.has(account.id)))
const selectedPlatform = computed(() => selectedAccounts.value[0]?.platform || '')
const selectedCapabilities = computed(() => selectedAccounts.value.map((account) => capabilities.value.find((item) => item.account_id === account.id)))
const unsupportedAccounts = computed(() => capabilities.value.filter((item) => !item.supported))
const capabilitiesUnknown = computed(() => Boolean(capabilityError.value) && selectedCapabilities.value.some((item) => !item))
const commonModels = computed<OrangeIQModel[]>(() => {
  const accountCaps = selectedCapabilities.value.filter((item): item is OrangeIQCapabilities => Boolean(item?.supported))
  if (!accountCaps.length || accountCaps.length !== selectedAccounts.value.length) return []
  return accountCaps[0].models.filter((model) => accountCaps.every((caps) => caps.models.some((candidate) => candidate.id === model.id)))
})
const activeModel = computed(() => manualModel.value.trim() || modelCandidate.value.trim())
const effortOptions = computed(() => {
  if (manualModel.value.trim()) return selectedPlatform.value === 'anthropic' ? [] : ['low', 'medium', 'high']
  const perAccount = selectedCapabilities.value.map((caps) =>
    caps?.models.find((model) => model.id === modelCandidate.value)?.reasoning_efforts || []
  )
  if (!perAccount.length || perAccount.some((items) => items.length === 0)) return []
  return perAccount[0].filter((effort) => perAccount.every((items) => items.includes(effort)))
})
const promptLength = computed(() => Array.from(prompt.value + (appendAnswerOnly.value ? ANSWER_ONLY_SUFFIX : '')).length)
const promptTooLong = computed(() => promptLength.value > 8192)
const actualPrompt = computed(() => prompt.value.trim() + (appendAnswerOnly.value ? ANSWER_ONLY_SUFFIX : ''))
const canStart = computed(() =>
  selectedAccounts.value.length > 0 && selectedAccounts.value.length <= MAX_ACCOUNTS &&
  activeModel.value.length > 0 && prompt.value.trim().length > 0 && expectedAnswer.value.trim().length > 0 &&
  !promptTooLong.value && !capabilitiesLoading.value && !unsupportedAccounts.value.length &&
  selectedCapabilities.value.length === selectedAccounts.value.length &&
  (capabilitiesUnknown.value || selectedCapabilities.value.every((item) => item?.supported))
)
const visibleAttempts = computed(() => verdictFilter.value
  ? attempts.value.filter((row) => row.result?.verdict === verdictFilter.value)
  : attempts.value)
const finishedCount = computed(() => attempts.value.filter((row) => row.state === 'done' || row.state === 'failed' || row.state === 'canceled').length)
const verdictCounts = computed(() => ({
  correct: attempts.value.filter((row) => row.result?.verdict === 'correct').length,
  incorrect: attempts.value.filter((row) => row.result?.verdict === 'incorrect').length,
  unknown: attempts.value.filter((row) => row.result?.verdict === 'unknown').length,
  canceled: attempts.value.filter((row) => row.state === 'canceled').length
}))

function draftKey(): string {
  const adminId = auth.user?.id ?? 'admin'
  return `orange.iqTest.draft.v1.${adminId}`
}

function saveDraft(): void {
  if (!persistReady) return
  try {
    localStorage.setItem(draftKey(), JSON.stringify({
      version: 1, preset: preset.value, prompt: prompt.value, expectedAnswer: expectedAnswer.value,
      matchMode: matchMode.value, appendAnswerOnly: appendAnswerOnly.value, modelCandidate: modelCandidate.value,
      manualModel: manualModel.value, reasoningEffort: reasoningEffort.value, concurrency: concurrency.value
    }))
  } catch { /* Local draft storage is optional. */ }
}

watch([preset, prompt, expectedAnswer, matchMode, appendAnswerOnly, modelCandidate, manualModel, reasoningEffort, concurrency], saveDraft)
watch([effortOptions, capabilitiesLoading], ([options, loading]) => {
  if (loading || selectedCapabilities.value.some((caps) => !caps)) return
  if (reasoningEffort.value && !options.includes(reasoningEffort.value)) reasoningEffort.value = ''
})

async function loadAccounts(targetPage: number): Promise<void> {
  accountsLoading.value = true
  accountError.value = ''
  try {
    const result = await adminAPI.accounts.list(targetPage, 50, {
      status: 'active',
      platform: platformFilter.value || undefined,
      type: typeFilter.value || undefined,
      group: groupFilter.value.trim() || undefined,
      search: search.value.trim() || undefined
    })
    accounts.value = result.items
    page.value = result.page
    pages.value = Math.max(1, result.pages)
  } catch (error) {
    accountError.value = extractError(error)
  } finally {
    accountsLoading.value = false
  }
}

function selectable(account: AccountListItem): boolean {
  const unexpired = !account.expires_at || account.expires_at * 1000 > Date.now()
  return account.status === 'active' && unexpired && ['openai', 'anthropic'].includes(account.platform) && ['oauth', 'apikey'].includes(account.type)
}

function platformConflict(account: AccountListItem): boolean {
  return selectedAccounts.value.length > 0 && account.platform !== selectedPlatform.value
}

function toggleAccount(account: AccountListItem): void {
  selectionNotice.value = ''
  const next = new Map(selectedById.value)
  if (next.has(account.id)) {
    next.delete(account.id)
  } else {
    if (!selectable(account)) {
      selectionNotice.value = t('orangeIQTest.account.noSelectable')
      return
    }
    if (next.size >= MAX_ACCOUNTS) {
      selectionNotice.value = t('orangeIQTest.account.limit')
      return
    }
    if (next.size && [...next.values()][0].platform !== account.platform) {
      selectionNotice.value = t('orangeIQTest.account.samePlatform')
      return
    }
    next.set(account.id, account)
  }
  selectedById.value = next
  capabilityError.value = ''
  if (next.size === 0) {
    capabilities.value = []
    modelCandidate.value = ''
  } else {
    capabilities.value = []
  }
}

function removeAccount(id: number): void {
  const next = new Map(selectedById.value)
  next.delete(id)
  selectedById.value = next
  capabilities.value = []
  capabilityError.value = ''
  if (!next.size) modelCandidate.value = ''
}

function clearSelection(): void {
  selectedById.value = new Map()
  capabilities.value = []
  modelCandidate.value = ''
  manualModel.value = ''
  capabilityError.value = ''
  selectionNotice.value = ''
}

function toggleCurrentPage(): void {
  if (pageSelected.value) {
    for (const account of accounts.value) selectedById.value.delete(account.id)
    selectedById.value = new Map(selectedById.value)
    capabilities.value = []
    capabilityError.value = ''
    return
  }
  const existing = [...selectedAccounts.value]
  const platform = existing[0]?.platform
  const compatible = accounts.value.filter((account) => selectable(account) && (!platform || account.platform === platform))
  const room = MAX_ACCOUNTS - existing.length
  for (const account of compatible.slice(0, room)) selectedById.value.set(account.id, account)
  selectedById.value = new Map(selectedById.value)
  capabilities.value = []
  capabilityError.value = ''
  if (compatible.length > room) selectionNotice.value = t('orangeIQTest.account.limit')
  if (existing.length && accounts.value.some((account) => selectable(account) && account.platform !== platform)) selectionNotice.value = t('orangeIQTest.account.samePlatform')
}

async function loadCapabilities(): Promise<void> {
  selectionController?.abort()
  const controller = new AbortController()
  selectionController = controller
  capabilitiesLoading.value = true
  capabilityError.value = ''
  capabilities.value = []
  try {
    const loaded = await Promise.all(selectedAccounts.value.map((account) =>
      getOrangeIQTestCapabilities(account.id, { signal: controller.signal })
    ))
    capabilities.value = loaded
    if (loaded.some((item) => !item.supported)) capabilityError.value = t('orangeIQTest.account.noSelectable')
    const ids = commonModels.value.map((model) => model.id)
    if (!ids.includes(modelCandidate.value)) modelCandidate.value = ids[0] || ''
    if (manualModel.value && modelCandidate.value) modelCandidate.value = ''
  } catch (error) {
    if (!controller.signal.aborted) capabilityError.value = `${t('orangeIQTest.question.loadModelsError')} ${extractError(error)}`
  } finally {
    if (selectionController === controller) capabilitiesLoading.value = false
  }
}

async function goStep(target: Step): Promise<void> {
  if (target === 2 && selectedAccounts.value.length === 0) {
    selectionNotice.value = t('orangeIQTest.question.noAccount')
    step.value = 1
    return
  }
  step.value = target
  if (target === 2 && !capabilities.value.length && !capabilitiesLoading.value) await loadCapabilities()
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

function makeAttempt(account: AccountListItem): IQAttempt {
  return { key: `${account.id}-${++attemptId}`, accountId: account.id, accountName: account.name, platform: account.platform, state: 'queued' }
}

async function startRun(): Promise<void> {
  if (running.value || !canStart.value) return
  const snapshot: RunSnapshot = Object.freeze({
    model: activeModel.value, effort: reasoningEffort.value, prompt: prompt.value.trim(),
    expectedAnswer: expectedAnswer.value.trim(), matchMode: matchMode.value,
    appendAnswerOnly: appendAnswerOnly.value, concurrency: Math.max(1, Math.min(3, concurrency.value))
  })
  runSnapshot.value = snapshot
  await executeAccounts(selectedAccounts.value, snapshot)
}

async function executeAccounts(targets: AccountListItem[], snapshot: RunSnapshot): Promise<void> {
  if (running.value || !targets.length) return
  step.value = 3
  running.value = true
  stopping.value = false
  notice.value = ''
  const batch = targets.map(makeAttempt)
  attempts.value.push(...batch)
  const queue = batch.slice()
  const workers = Array.from({ length: Math.min(snapshot.concurrency, queue.length) }, () => worker(queue, snapshot))
  await Promise.all(workers)
  running.value = false
  stopping.value = false
}

async function worker(queue: IQAttempt[], snapshot: RunSnapshot): Promise<void> {
  while (queue.length && !stopping.value) {
    const row = queue.shift()
    if (!row) return
    await runAttempt(row, snapshot)
  }
  if (stopping.value) {
    for (const row of queue) row.state = 'canceled'
  }
}

async function runAttempt(row: IQAttempt, snapshot: RunSnapshot): Promise<void> {
  row.state = 'running'
  const controller = new AbortController()
  controllers.set(row.key, controller)
  try {
    row.result = await runOrangeIQTest({
      account_id: row.accountId,
      model: snapshot.model,
      reasoning_effort: snapshot.effort || undefined,
      prompt: snapshot.prompt,
      expected_answer: snapshot.expectedAnswer,
      match_mode: snapshot.matchMode,
      append_answer_only: snapshot.appendAnswerOnly
    }, { signal: controller.signal })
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

async function retryOne(accountId: number): Promise<void> {
  if (running.value || !canStart.value) return
  const account = selectedById.value.get(accountId)
  if (!account) return
  const snapshot: RunSnapshot = Object.freeze({
    model: activeModel.value, effort: reasoningEffort.value, prompt: prompt.value.trim(),
    expectedAnswer: expectedAnswer.value.trim(), matchMode: matchMode.value,
    appendAnswerOnly: appendAnswerOnly.value, concurrency: Math.max(1, Math.min(3, concurrency.value))
  })
  runSnapshot.value = snapshot
  await executeAccounts([account], snapshot)
}

async function rerunSelected(): Promise<void> {
  if (!canStart.value) {
    await goStep(2)
    return
  }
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
  try {
    await navigator.clipboard.writeText(value)
    notice.value = t('orangeIQTest.results.copied')
  } catch {
    notice.value = t('orangeIQTest.results.copiedFailed')
  }
}

function exportResults(): void {
  const payload = {
    exported_at: new Date().toISOString(),
    parameters: runSnapshot.value ? {
      model: runSnapshot.value.model,
      reasoning_effort: runSnapshot.value.effort || null,
      expected_answer: runSnapshot.value.expectedAnswer,
      match_mode: runSnapshot.value.matchMode
    } : null,
    results: attempts.value.map((row) => ({ account_id: row.accountId, account_name: row.accountName, platform: row.platform, state: row.state, ...row.result, error: row.error }))
  }
  const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `orange-iq-test-${new Date().toISOString().replace(/[:.]/g, '-')}.json`
  link.click()
  URL.revokeObjectURL(url)
}

function extractError(error: unknown): string {
  const typed = error as { message?: string; response?: { data?: { message?: string; error?: string | { message?: string } } } }
  const data = typed?.response?.data
  if (typeof data?.error === 'string') return data.error
  if (data?.error && typeof data.error === 'object' && data.error.message) return data.error.message
  return data?.message || typed?.message || String(error)
}

function beforeUnload(event: BeforeUnloadEvent): void {
  if (!running.value) return
  event.preventDefault()
  event.returnValue = ''
}

onBeforeRouteLeave(() => {
  if (!running.value) return true
  if (!window.confirm(t('orangeIQTest.actions.stop'))) return false
  stopRun()
  return true
})

onMounted(() => {
  try {
    const saved = JSON.parse(localStorage.getItem(draftKey()) || 'null') as Record<string, unknown> | null
    if (saved?.version === 1) {
      if (saved.preset === 'candy' || saved.preset === 'custom') preset.value = saved.preset
      if (typeof saved.prompt === 'string') prompt.value = saved.prompt
      if (typeof saved.expectedAnswer === 'string') expectedAnswer.value = saved.expectedAnswer
      if (saved.matchMode === 'integer' || saved.matchMode === 'text') matchMode.value = saved.matchMode
      if (typeof saved.appendAnswerOnly === 'boolean') appendAnswerOnly.value = saved.appendAnswerOnly
      if (typeof saved.modelCandidate === 'string') modelCandidate.value = saved.modelCandidate
      if (typeof saved.manualModel === 'string') manualModel.value = saved.manualModel
      if (typeof saved.reasoningEffort === 'string') reasoningEffort.value = saved.reasoningEffort
      if (saved.concurrency === 1 || saved.concurrency === 2 || saved.concurrency === 3) concurrency.value = saved.concurrency
    }
  } catch { /* Ignore an invalid local draft. */ }
  persistReady = true
  void loadAccounts(1)
  window.addEventListener('beforeunload', beforeUnload)
})

onBeforeUnmount(() => {
  selectionController?.abort()
  for (const controller of controllers.values()) controller.abort()
  window.removeEventListener('beforeunload', beforeUnload)
})
</script>
