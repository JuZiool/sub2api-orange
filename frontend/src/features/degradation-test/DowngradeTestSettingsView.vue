<template>
  <AppLayout>
    <main class="mx-auto w-full max-w-5xl space-y-6 p-4 sm:p-6">
      <header class="border-b border-gray-200 pb-4 dark:border-dark-700">
        <h1 class="text-xl font-semibold text-gray-900 dark:text-white">{{ t('orangeDowngradeTest.settingsTitle') }}</h1>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('orangeDowngradeTest.settingsDescription') }}</p>
      </header>

      <section class="space-y-4 border-b border-gray-200 pb-5 dark:border-dark-700">
        <h2 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('orangeDowngradeTest.switches') }}</h2>
        <label class="flex items-start justify-between gap-4">
          <span class="min-w-0">
            <span class="block text-sm font-medium text-gray-800 dark:text-gray-200">{{ t('orangeDowngradeTest.visibleSwitch') }}</span>
            <span class="mt-1 block text-xs text-gray-500">{{ t('orangeDowngradeTest.visibleHint') }}</span>
          </span>
          <input type="checkbox" class="mt-1 h-4 w-4 accent-primary-600" :checked="visibleEnabled" :disabled="switchSaving || loading" @change="setFeature(ORANGE_FEATURE_KEYS.downgradeTestVisibleEnabled, $event)" />
        </label>
        <label class="flex items-start justify-between gap-4">
          <span class="min-w-0">
            <span class="block text-sm font-medium text-gray-800 dark:text-gray-200">{{ t('orangeDowngradeTest.scheduleSwitch') }}</span>
            <span class="mt-1 block text-xs text-gray-500">{{ t('orangeDowngradeTest.scheduleHint') }}</span>
          </span>
          <input type="checkbox" class="mt-1 h-4 w-4 accent-primary-600" :checked="scheduleEnabled" :disabled="switchSaving || loading" @change="setFeature(ORANGE_FEATURE_KEYS.downgradeTestScheduleEnabled, $event)" />
        </label>
      </section>

      <div v-if="loading" class="py-8 text-sm text-gray-500">{{ t('orangeDowngradeTest.loadingSettings') }}</div>
      <div v-else-if="loadError" role="alert" class="border-y border-red-200 py-4 text-sm text-red-700 dark:border-red-900 dark:text-red-300">
        {{ t('orangeDowngradeTest.settingsLoadFailed') }}
        <button type="button" class="btn btn-secondary btn-sm ml-3" @click="load">{{ t('orangeDowngradeTest.retry') }}</button>
      </div>
      <form v-else class="space-y-5" @submit.prevent="save">
        <section class="grid gap-4 sm:grid-cols-2">
          <label class="block">
            <span class="input-label">{{ t('orangeDowngradeTest.account') }}</span>
            <select v-model.number="config.account_id" class="input w-full" :disabled="saving" @change="loadCapabilities">
              <option :value="0">{{ t('orangeDowngradeTest.selectAccount') }}</option>
              <option v-for="account in accounts" :key="account.id" :value="account.id">{{ account.name }} · {{ account.platform }} · #{{ account.id }}</option>
            </select>
          </label>
          <label class="block">
            <span class="input-label">{{ t('orangeDowngradeTest.model') }}</span>
            <select v-model="config.model" class="input w-full" :disabled="saving || !models.length" @change="normalizeEffort">
              <option value="">{{ t('orangeDowngradeTest.selectModel') }}</option>
              <option v-for="model in models" :key="model.id" :value="model.id">{{ model.display_name }} · {{ model.id }}</option>
            </select>
          </label>
          <label class="block">
            <span class="input-label">{{ t('orangeDowngradeTest.effort') }}</span>
            <select v-model="config.reasoning_effort" class="input w-full" :disabled="saving || !selectedModel">
              <option value="">{{ t('orangeDowngradeTest.noEffort') }}</option>
              <option v-for="effort in selectedModel?.reasoning_efforts || []" :key="effort" :value="effort">{{ effort }}</option>
            </select>
          </label>
          <label class="block">
            <span class="input-label">{{ t('orangeDowngradeTest.cron') }}</span>
            <input v-model="config.cron_expression" class="input w-full font-mono" maxlength="100" :disabled="saving" placeholder="0 * * * *" />
            <span class="mt-1 block text-xs text-gray-500">{{ t('orangeDowngradeTest.cronHint') }}</span>
          </label>
        </section>

        <section class="space-y-4 border-y border-gray-200 py-4 dark:border-dark-700">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <h2 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('orangeDowngradeTest.questions') }}</h2>
            <button type="button" class="btn btn-secondary btn-sm" :disabled="saving || config.questions.length >= 20" @click="addQuestion">{{ t('orangeDowngradeTest.addQuestion') }}</button>
          </div>
          <div v-for="(question, index) in config.questions" :key="index" class="grid gap-3 border-b border-gray-100 pb-4 last:border-0 dark:border-dark-700 lg:grid-cols-[minmax(0,1fr)_220px_150px_36px]">
            <label class="block">
              <span class="input-label">{{ t('orangeDowngradeTest.questionNumber', { number: index + 1 }) }}</span>
              <textarea v-model="question.prompt" class="input min-h-24 w-full resize-y" maxlength="8192" :disabled="saving" />
            </label>
            <label class="block">
              <span class="input-label">{{ t('orangeDowngradeTest.expectedAnswer') }}</span>
              <input v-model="question.expected_answer" class="input w-full" maxlength="1000" :disabled="saving" />
            </label>
            <label class="block">
              <span class="input-label">{{ t('orangeDowngradeTest.matchMode') }}</span>
              <select v-model="question.match_mode" class="input w-full" :disabled="saving">
                <option value="integer">{{ t('orangeDowngradeTest.integerMatch') }}</option>
                <option value="text">{{ t('orangeDowngradeTest.textMatch') }}</option>
              </select>
            </label>
            <button type="button" class="btn btn-secondary self-end" :disabled="saving || config.questions.length <= 1" :aria-label="t('orangeDowngradeTest.removeQuestion')" @click="removeQuestion(index)">×</button>
          </div>
        </section>

        <div class="flex flex-wrap items-center justify-between gap-3">
          <p role="status" class="text-sm" :class="saveError ? 'text-rose-700 dark:text-rose-400' : 'text-emerald-700 dark:text-emerald-400'">{{ saveError || savedMessage }}</p>
          <button type="submit" class="btn btn-primary" :disabled="saving || !config.account_id || !config.model || !config.questions.length">
            {{ saving ? t('orangeDowngradeTest.saving') : t('orangeDowngradeTest.save') }}
          </button>
        </div>
      </form>
    </main>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import { adminAPI } from '@/api/admin'
import { getAdminOrangeFeatures, updateAdminOrangeFeatures } from '@/api/orange'
import { getOrangeDowngradeCapabilities, getOrangeDowngradeConfig, saveOrangeDowngradeConfig, type OrangeDowngradeConfig, type OrangeDowngradeModel } from '@/api/orangeDowngradeTest'
import { ORANGE_FEATURE_KEYS, useOrangeFeaturesStore } from '@/stores/orangeFeatures'
import type { AccountListItem } from '@/types'

const { t } = useI18n()
const orangeFeatures = useOrangeFeaturesStore()
const loading = ref(true)
const loadError = ref(false)
const saving = ref(false)
const switchSaving = ref(false)
const saveError = ref('')
const savedMessage = ref('')
const accounts = ref<AccountListItem[]>([])
const models = ref<OrangeDowngradeModel[]>([])
const visibleEnabled = ref(false)
const scheduleEnabled = ref(false)
const config = reactive<OrangeDowngradeConfig>({ account_id: 0, model: '', reasoning_effort: '', cron_expression: '0 * * * *', questions: [{ prompt: '', expected_answer: '', match_mode: 'integer' }] })
const selectedModel = computed(() => models.value.find((model) => model.id === config.model))

function normalizeEffort(): void {
  if (!selectedModel.value?.reasoning_efforts.includes(config.reasoning_effort)) config.reasoning_effort = ''
}

async function loadCapabilities(): Promise<void> {
  config.model = ''
  config.reasoning_effort = ''
  models.value = []
  if (!config.account_id) return
  try {
    const caps = await getOrangeDowngradeCapabilities(config.account_id)
    if (caps.supported) models.value = caps.models
    else saveError.value = t('orangeDowngradeTest.unsupportedAccount')
  } catch {
    saveError.value = t('orangeDowngradeTest.settingsLoadFailed')
  }
}

async function listAccounts(platform: 'openai' | 'anthropic'): Promise<AccountListItem[]> {
  const filters = { platform, status: 'active', lite: 'true' }
  const first = await adminAPI.accounts.list(1, 100, filters)
  const pageCount = Math.min(first.pages, 20)
  if (pageCount <= 1) return first.items
  const remaining = await Promise.all(Array.from({ length: pageCount - 1 }, (_, index) =>
    adminAPI.accounts.list(index + 2, 100, filters)
  ))
  return [...first.items, ...remaining.flatMap((page) => page.items)]
}

async function load(): Promise<void> {
  loading.value = true
  loadError.value = false
  saveError.value = ''
  try {
    const [stored, featureResponse, openAI, anthropic] = await Promise.all([
      getOrangeDowngradeConfig(),
      getAdminOrangeFeatures(),
      listAccounts('openai'),
      listAccounts('anthropic')
    ])
    Object.assign(config, stored, { questions: stored.questions?.length ? stored.questions : [{ prompt: '', expected_answer: '', match_mode: 'integer' as const }] })
    visibleEnabled.value = featureResponse.items[ORANGE_FEATURE_KEYS.downgradeTestVisibleEnabled] ?? false
    scheduleEnabled.value = featureResponse.items[ORANGE_FEATURE_KEYS.downgradeTestScheduleEnabled] ?? false
    orangeFeatures.apply(featureResponse.items)
    accounts.value = [...openAI, ...anthropic]
    if (config.account_id) {
      const caps = await getOrangeDowngradeCapabilities(config.account_id)
      if (caps.supported) models.value = caps.models
      if (!models.value.some((model) => model.id === config.model)) config.model = ''
      normalizeEffort()
    }
  } catch (error) {
    console.warn('[DowngradeTestSettings] load failed', error)
    loadError.value = true
  } finally {
    loading.value = false
  }
}

async function setFeature(key: string, event: Event): Promise<void> {
  if (switchSaving.value) return
  const next = (event.target as HTMLInputElement).checked
  const previous = key === ORANGE_FEATURE_KEYS.downgradeTestVisibleEnabled ? visibleEnabled.value : scheduleEnabled.value
  if (key === ORANGE_FEATURE_KEYS.downgradeTestVisibleEnabled) visibleEnabled.value = next
  else scheduleEnabled.value = next
  switchSaving.value = true
  saveError.value = ''
  try {
    const response = await updateAdminOrangeFeatures({ [key]: next })
    orangeFeatures.apply(response.items)
  } catch {
    if (key === ORANGE_FEATURE_KEYS.downgradeTestVisibleEnabled) visibleEnabled.value = previous
    else scheduleEnabled.value = previous
    saveError.value = t('orangeDowngradeTest.switchSaveFailed')
  } finally { switchSaving.value = false }
}

function addQuestion(): void {
  if (config.questions.length < 20) config.questions.push({ prompt: '', expected_answer: '', match_mode: 'integer' })
}
function removeQuestion(index: number): void {
  if (config.questions.length > 1) config.questions.splice(index, 1)
}

async function save(): Promise<void> {
  saving.value = true
  saveError.value = ''
  savedMessage.value = ''
  try {
    const saved = await saveOrangeDowngradeConfig({ ...config, questions: config.questions.map((question) => ({ ...question })) })
    Object.assign(config, saved)
    savedMessage.value = t('orangeDowngradeTest.saved')
  } catch (error) {
    saveError.value = error instanceof Error ? error.message : t('orangeDowngradeTest.saveFailed')
  } finally { saving.value = false }
}

onMounted(() => { void load() })
</script>
