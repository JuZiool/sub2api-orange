<template>
  <details v-if="supported" class="rounded-xl border border-gray-200 text-sm text-gray-700 dark:border-dark-500 dark:text-dark-100"
    @toggle="toggle">
    <summary class="cursor-pointer px-3 py-2.5 font-medium">
      {{ t('oc.title') }}
      <span class="ml-1 text-xs font-normal text-gray-500 dark:text-dark-300">{{ t('oc.hint') }}</span>
    </summary>
    <div v-if="opened" class="space-y-3 px-3 pb-3">
      <p v-if="dirty" class="text-amber-600">{{ t('oc.dirty') }}</p>
      <template v-else>
        <div class="flex flex-wrap items-center gap-2">
          <select v-model="endpoint" :disabled="busy" class="input min-w-0 flex-1" :aria-label="t('oc.endpoint')">
            <option v-for="key in endpoints" :key="key" :value="key">{{ labels[key] }}</option>
          </select>
          <button type="button" class="btn btn-secondary btn-sm" :disabled="busy" @click="run('read')">{{ t('oc.refresh') }}</button>
        </div>
        <p v-if="message" role="status" class="text-xs" :class="failed ? 'text-red-500' : 'text-primary-600'">{{ message }}</p>
        <template v-if="policy">
          <p v-if="policy.stale" class="text-xs text-amber-600">{{ t('oc.stale') }}</p>
          <div class="space-y-1 rounded-lg bg-gray-50 p-2.5 text-xs dark:bg-dark-800">
            <div class="flex flex-wrap justify-between gap-1 font-medium">
              <span>{{ t('oc.current') }}</span><span>{{ t('oc.' + policy.mode) }}</span>
            </div>
            <div v-for="code in codecs" :key="code" class="flex flex-wrap items-center justify-between gap-1">
              <span>{{ t('oc.' + code) }}</span>
              <span class="text-gray-500 dark:text-dark-300">{{ tested(policy.results[code]) }}</span>
              <span :class="passed(code) ? 'text-emerald-600 dark:text-emerald-400' : ''">{{ state(policy.results[code]) }}</span>
            </div>
          </div>
          <div class="flex flex-wrap gap-2">
            <select v-model="mode" :disabled="busy" class="input min-w-0 flex-1" :aria-label="t('oc.mode')">
              <option v-for="key in modes" :key="key" :value="key" :disabled="!allowed(key)">{{ t('oc.' + key) }}</option>
            </select>
            <button type="button" class="btn btn-primary btn-sm" :disabled="busy || !allowed(mode) || disabled"
              @click="run('apply', mode)">{{ t('oc.apply') }}</button>
          </div>
          <p class="text-xs leading-5 text-gray-500 dark:text-dark-300">{{ t('oc.policyHint') }}</p>
          <p v-if="codecs.some(code => !canEnable(code))" class="text-xs text-amber-600">{{ t('oc.blocked') }}</p>
          <details class="space-y-2 text-xs">
            <summary class="cursor-pointer font-medium">{{ t('oc.optionalTest') }}</summary>
            <label class="flex flex-col gap-1 text-xs font-medium">
              {{ t('oc.model') }}
              <input v-model.trim="model" class="input" maxlength="256" :placeholder="t('oc.modelHint')" :disabled="busy" @keydown.enter.prevent />
            </label>
            <p class="text-xs leading-5 text-gray-500 dark:text-dark-300">{{ t('oc.cost') }}</p>
            <div class="flex flex-wrap gap-2">
              <button v-for="key in tests" :key="key" type="button" class="btn btn-secondary btn-sm"
                :disabled="busy || !model || disabled" @click="run('test', key)">{{ t(testLabels[key]) }}</button>
              <button v-if="testing === 'test'" type="button" class="btn btn-secondary btn-sm" @click="stop">{{ t('oc.stop') }}</button>
            </div>
            <div v-for="row in report?.attempts?.filter(row => !row.stream)" :key="row.encoding" class="flex flex-wrap justify-between gap-1 text-xs tabular-nums">
              <span>{{ t('oc.' + row.encoding) }} · {{ t('oc.' + row.result) }} {{ row.status || '' }}</span>
              <span>{{ row.raw }} B → {{ row.sent ? row.sent + ' B' : '—' }}</span>
            </div>
          </details>
          <StreamUploadControls v-model="model" :policy="policy" :attempt="report?.attempts?.find(row => row.stream)"
            :busy="busy" :testing="testing === 'verify'" :disabled="disabled"
            @enable="run('stream')" @verify="run('verify')" @disable="run('buffered')" @stop="stop" />
        </template>
        <CompressionStats v-if="account?.platform === 'openai'" :account-id="account.id" />
      </template>
    </div>
  </details>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Account } from '@/types'
import { compressionAPI } from '@/api/orange'
import CompressionStats from './CompressionStats.vue'
import StreamUploadControls from './StreamUploadControls.vue'
import { streamCodec, streamGrants, type Codec, type CodecState, type Endpoint, type Mode, type Report } from './types'

const props = defineProps<{
  account: Account | null
  baseUrl?: string
  keyChanged?: boolean
  proxyId?: number | null
  selectedModel?: string
  disabled?: boolean
}>()
const { t } = useI18n()
const supported = computed(() => props.account?.type === 'apikey' && ['openai', 'anthropic'].includes(props.account.platform))
const dirty = computed(() => {
  const a = props.account
  if (!a || props.baseUrl == null) return false
  const saved = a.credentials?.base_url || (a.platform === 'openai' ? 'https://api.openai.com' : 'https://api.anthropic.com')
  return props.keyChanged || props.baseUrl.trim() !== saved || (props.proxyId || null) !== (a.proxy_id || null)
})
const endpoints = computed<Endpoint[]>(() => props.account?.platform === 'anthropic' ? ['messages'] : ['responses', 'chat'])
const labels = { responses: 'Responses', chat: 'Chat Completions', messages: 'Messages' }
const endpoint = ref<Endpoint>(props.account?.platform === 'anthropic' ? 'messages' :
  props.account?.extra?.openai_responses_supported === false ? 'chat' : 'responses')
const codecs: Codec[] = ['zstd', 'gzip']
const tests = ['auto', ...codecs] as const
const testLabels = { auto: 'oc.test_auto', zstd: 'oc.test_zstd', gzip: 'oc.test_gzip' }
const modes: Mode[] = ['inherit', 'off', 'auto', ...codecs]
const opened = ref(false)
const model = ref(props.selectedModel || '')
const mode = ref<Mode>('inherit')
const message = ref('')
const failed = ref(false)
const testing = ref<'test' | 'verify'>()
const busy = ref(false)
const report = ref<Report>()
const policy = computed(() => report.value?.policy)
const passed = (code: Codec) => policy.value?.results[code].result === 'passed'
function canEnable(code: Codec) {
  const c = policy.value?.results[code]
  return !!c && (passed(code) || (!c.rejected && (!c.result || c.result === 'unknown')))
}
const allowed = (key: Mode) => key === 'off' || key === 'inherit' || (key === 'auto' ? codecs.some(canEnable) : canEnable(key))
const tested = (c: CodecState) => c.tested_at ? new Date(c.tested_at * 1000).toLocaleString() : '—'
function state(c: CodecState) {
  if (c.rejected && c.result !== 'passed') return t('oc.rejected')
  if (c.paused_until && c.paused_until * 1000 > Date.now()) return t('oc.paused', { time: new Date(c.paused_until * 1000).toLocaleTimeString() })
  return t('oc.' + (c.result || 'untested')) + (c.enabled ? ' · ' + t('oc.active') : '')
}
let pending: AbortController | undefined
function stop() {
  pending?.abort()
  busy.value = false
  testing.value = undefined
  message.value = ''
}
function toggle(e: Event) {
  opened.value = (e.currentTarget as HTMLDetailsElement).open
}
async function run(action: 'test' | 'apply' | 'read' | 'stream' | 'verify' | 'buffered', choice: Mode = 'auto') {
  if (!props.account || dirty.value || !opened.value) return
  if (action !== 'read' && (busy.value || props.disabled)) return
  const codec = streamCodec(policy.value)
  if ((action === 'stream' || action === 'verify') && (!codec || policy.value?.results[codec].stream)) return
  if (action === 'verify' && !model.value.trim()) return
  stop()
  const controller = pending = new AbortController()
  const { signal } = controller
  failed.value = false
  testing.value = action === 'test' || action === 'verify' ? action : undefined
  busy.value = true
  message.value = t(testing.value ? 'oc.testing' : 'oc.loading')
  const api = compressionAPI(props.account.id)
  const version = policy.value?.version ?? 0
  try {
    let result: Report
    if (action === 'read') {
      result = await api.read(endpoint.value, signal)
    } else if (action === 'test' || action === 'verify') {
      result = await api.test(endpoint.value, action === 'verify' ? 'stream' : choice, version, model.value, signal)
    } else {
      result = await api.apply(endpoint.value, action === 'apply' ? choice : action, version, signal)
    }
    if (signal.aborted) return
    report.value = result
    if (action === 'stream') {
      const active = streamCodec(result.policy)
      failed.value = !active || !result.policy.results[active].stream
      message.value = t(failed.value ? 'oc.failed' : 'oc.streamDirectEnabled')
      return
    }
    if (action === 'verify') {
      // 自动策略可能在等待期间切换算法，以实际探测和保存结果为准。
      const attempt = result.attempts?.find(row => row.stream)
      failed.value = attempt?.result !== 'passed' || attempt.encoding === 'identity' || !result.policy.results[attempt.encoding].stream
      message.value = t(failed.value ? 'oc.streamFailed' : 'oc.streamEnabled')
      return
    }
    if (action === 'buffered') {
      failed.value = streamGrants(result.policy).length > 0
      message.value = t(failed.value ? 'oc.failed' : 'oc.streamDisabled')
      return
    }
    const recommended = action === 'test' && result.attempts?.some(row => row.encoding !== 'identity' && row.result === 'passed')
    mode.value = recommended ? 'auto' : result.policy.mode
    message.value = action === 'read' ? '' : action === 'apply' ? t('oc.applied') : t(recommended ? 'oc.recommend' : 'oc.review')
  } catch {
    if (signal.aborted) return
    failed.value = true
    message.value = t('oc.failed')
  } finally {
    if (!signal.aborted) {
      busy.value = false
      testing.value = undefined
    }
  }
}
watch(() => props.selectedModel, value => { model.value = value || '' })
watch([opened, dirty, endpoint], () => {
  stop()
  report.value = undefined
  if (opened.value && !dirty.value) void run('read')
})
onBeforeUnmount(stop)
</script>
