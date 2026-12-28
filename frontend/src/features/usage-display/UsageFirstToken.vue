<!-- Orange 特有：首字明细仅在查看时加载，交互不改变原表格列宽。 -->
<template>
  <button
    ref="anchor"
    type="button"
    class="w-fit rounded text-left font-medium tabular-nums underline decoration-dotted underline-offset-[3px] hover:decoration-solid focus-visible:ring-2 focus-visible:ring-sky-400"
    :class="tone"
    :aria-label="t('orangeFirstToken.title') + ' ' + text"
    :aria-expanded="open"
    :aria-describedby="open ? panelId : undefined"
    @mouseenter="hover" @mouseleave="leave" @focus="focus" @blur="blur"
    @keydown="scrollDetails"
    @click.stop="toggle"
  >{{ text }}</button>
  <Teleport to="body">
    <div
      v-if="open" :id="panelId" ref="panel" role="tooltip"
      class="fixed z-[9999] w-[348px] max-w-[calc(100vw-16px)] overflow-y-auto overscroll-contain rounded-xl border border-slate-700 bg-slate-900 p-3 text-xs leading-5 text-slate-100 shadow-xl sm:p-4"
      :style="position" @mouseenter="clearDelay" @mouseleave="leave"
    >
      <div class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5">
        <strong class="text-sm font-semibold">{{ t('orangeFirstToken.title') }}</strong>
        <span v-if="breakdown?.totalMs != null" class="ml-auto whitespace-nowrap text-slate-300">
          {{ t(breakdown.preForwardMs == null ? 'orangeFirstToken.forwardTotal' : 'orangeFirstToken.siteTotal') }}
          <strong class="ml-1 text-base font-semibold tabular-nums text-white">{{ formatSeconds(breakdown.totalMs) }}</strong>
        </span>
        <span v-else class="text-base font-semibold tabular-nums text-white">{{ text }}</span>
      </div>
      <div v-if="detail && breakdown?.preForwardMs != null" class="mt-1 flex flex-wrap gap-x-1.5 tabular-nums text-slate-300">
        <span>{{ t('orangeFirstToken.beforeForward') }} {{ formatSeconds(breakdown.preForwardMs) }}</span>
        <span>+ {{ t('orangeFirstToken.tableTotal') }} {{ formatSeconds(detail.first_token_ms) }}</span>
      </div>
      <div v-if="!admin" class="mt-1 flex flex-wrap justify-between gap-x-2 text-slate-300">
        <span class="break-all">{{ row.model }}</span>
        <span class="tabular-nums">{{ formatDateTime(row.created_at) }}</span>
      </div>
      <FirstTokenStages v-if="breakdown" :breakdown="breakdown" :admin="admin" />
      <p v-else class="mt-2 text-slate-300" role="status">
        {{ t(!admin && status === 'empty' ? 'orangeFirstToken.userEmpty' : 'orangeFirstToken.' + status) }}
      </p>
      <dl class="mt-3 grid grid-cols-[auto_minmax(36%,1fr)] gap-x-2 gap-y-0.5 border-t border-slate-700 pt-2 text-slate-400">
        <template v-for="[label, value] in fields" :key="label">
          <dt>{{ t('orangeFirstToken.' + label) }}</dt>
          <dd class="text-right font-medium tabular-nums text-slate-100">{{ value }}</dd>
        </template>
      </dl>
      <p v-if="breakdown?.totalMs != null" class="mt-2 border-t border-slate-700 pt-2 text-[11px] leading-4 text-slate-400">
        {{ t(breakdown.preForwardMs == null ? 'orangeFirstToken.legacyNote' : 'orangeFirstToken.note') }}
        <span v-if="admin">{{ t('orangeFirstToken.activeNote') }}</span>
      </p>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch, type CSSProperties } from 'vue'
import { useI18n } from 'vue-i18n'
import { getMyOrangeFirstToken, getOrangeFirstToken } from '@/api/orange'
import { formatDateTime } from '@/utils/format'
import { getTooltipPosition } from '@/utils/floatingPanel'
import type { AdminUsageLog } from '@/types'
import FirstTokenStages from './FirstTokenStages.vue'
import { formatBodySize, formatSavingsPercent, formatSeconds, type FirstTokenDetail, type FirstTokenTiming } from './firstToken'
import { firstTokenBreakdown } from './firstTokenBreakdown'

const props = withDefaults(defineProps<{ row: AdminUsageLog; text: string; tone: string; admin?: boolean }>(), { admin: false })
const { t } = useI18n()
const anchor = ref<HTMLButtonElement>()
const panel = ref<HTMLElement>()
const panelId = computed(() => 'orange-first-token-' + props.row.id)
const position = ref<CSSProperties>({ visibility: 'hidden' })
const open = ref(false)
const detail = ref<FirstTokenTiming | FirstTokenDetail | null>(null)
const breakdown = computed(() => detail.value && firstTokenBreakdown(detail.value, props.admin))
const status = ref<'loading' | 'empty' | 'failed'>('loading')
const encoding = (value: string) => {
  if (!value) return '—'
  return ['identity', 'other'].includes(value) ? t('orangeFirstToken.' + value) : value
}
const fields = computed(() => {
  const row = props.row
  const uncached = (row.input_tokens ?? 0) + (row.cache_creation_tokens ?? 0)
  const rows: [string, string][] = [
    ['context', (uncached + (row.cache_read_tokens ?? 0)).toLocaleString() + ' tokens'],
    ['uncached', uncached.toLocaleString() + ' tokens']
  ]
  const d = detail.value
  if (!props.admin && d) rows.push(['requestSize', formatBodySize(d.request_bytes)])
  if (props.admin && d && 'protocol' in d) {
    const reuse = d.reused == null ? '' : ' · ' + t(d.reused ? 'orangeFirstToken.reused' : 'orangeFirstToken.fresh')
    rows.push(
      ['request', formatBodySize(d.request_bytes) + ' → ' + formatBodySize(d.sent_bytes)],
      ['encoding', encoding(d.request_encoding) + ' / ' + encoding(d.response_encoding)],
      ['transport', (d.protocol || '—') + reuse],
      ['active', String(d.other_in_flight)],
      ['switches', String(d.switches)]
    )
    if (d.compression_verified && d.request_bytes && d.sent_bytes != null) {
      const saved = d.request_bytes - d.sent_bytes
      rows.push(['saved', formatBodySize(saved) + ' · ' + formatSavingsPercent(saved, d.request_bytes)])
    }
    if (d.compression_us != null) rows.push(['encodingTime', formatSeconds(d.compression_us / 1000)])
    if (d.compression_reason && d.compression_reason !== 'compressed') {
      rows.push(['skip', t('orangeFirstToken.reasons.' + d.compression_reason)])
    }
  }
  return rows
})

let pinned = false
let timer: ReturnType<typeof setTimeout> | undefined
let controller: AbortController | undefined
function clearDelay() { clearTimeout(timer) }
function hover() {
  clearDelay()
  if (!open.value) timer = setTimeout(show, 160)
}
function leave() {
  clearDelay()
  if (!pinned) timer = setTimeout(close, 140)
}
function focus() {
  if (anchor.value?.matches(':focus-visible')) show()
}
function blur() {
  if (!pinned) close()
}
function toggle() {
  if (pinned) return close()
  pinned = true
  show()
}
function place() {
  if (!anchor.value || !panel.value) return
  const box = panel.value
  const height = Math.min(box.scrollHeight + 2, window.innerHeight - 16)
  const pos = getTooltipPosition(anchor.value.getBoundingClientRect(), { width: box.offsetWidth, height },
    window.innerWidth, window.innerHeight, 'right')
  position.value = { left: pos.left + 'px', top: pos.top + 'px', maxHeight: 'calc(100dvh - 16px)' }
}
function outside(e: Event) {
  if (panel.value?.contains(e.target as Node) || anchor.value?.contains(e.target as Node)) return
  close()
}
function escape(e: KeyboardEvent) {
  if (e.key === 'Escape' || e.key === 'Tab') close()
}
// 窄屏时焦点仍在表格按钮，允许键盘滚动浮层而不触发表格滚动关闭。
function scrollDetails(e: KeyboardEvent) {
  const box = panel.value
  if (!box || box.scrollHeight <= box.clientHeight || e.ctrlKey || e.altKey || e.metaKey) return
  const steps: Record<string, number> = { ArrowDown: 40, ArrowUp: -40, PageDown: box.clientHeight, PageUp: -box.clientHeight }
  const step = steps[e.key]
  if (typeof step !== 'number') return
  e.preventDefault()
  box.scrollTop += step
}
function show() {
  clearDelay()
  if (open.value) return
  document.dispatchEvent(new Event('orange:first-token-open'))
  open.value = true
  document.addEventListener('orange:first-token-open', close)
  document.addEventListener('pointerdown', outside, true)
  document.addEventListener('scroll', outside, true)
  document.addEventListener('keydown', escape)
  window.addEventListener('resize', place)
  if (!detail.value) void load()
  void nextTick(place)
}
async function load() {
  const ctrl = new AbortController()
  controller = ctrl
  status.value = 'loading'
  try {
    const fetchDetail = props.admin ? getOrangeFirstToken : getMyOrangeFirstToken
    const data = await fetchDetail(props.row.id, ctrl.signal)
    if (ctrl.signal.aborted) return
    detail.value = data
    if (!data) status.value = 'empty'
  } catch {
    if (!ctrl.signal.aborted) status.value = 'failed'
  } finally {
    if (!ctrl.signal.aborted) void nextTick(place)
  }
}
function close() {
  clearDelay()
  if (!open.value) return
  open.value = pinned = false
  controller?.abort()
  position.value = { visibility: 'hidden' }
  document.removeEventListener('orange:first-token-open', close)
  document.removeEventListener('pointerdown', outside, true)
  document.removeEventListener('scroll', outside, true)
  document.removeEventListener('keydown', escape)
  window.removeEventListener('resize', place)
}
watch([() => props.row.id, () => props.admin], () => {
  close()
  detail.value = null
})
onBeforeUnmount(close)
</script>
