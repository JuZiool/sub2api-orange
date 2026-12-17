<template>
  <button type="button" class="btn btn-secondary" @click="open">
    <Icon name="gift" size="md" class="mr-2 text-red-500" />
    {{ t('orangePacket.title') }}
  </button>
  <BaseDialog :show="visible" :width="tab === 'records' ? 'wide' : 'normal'" :title="t('orangePacket.title')" :show-close-button="!saving"
    :close-on-escape="!saving" @close="visible = false">
    <div class="mb-5 flex gap-1 rounded-xl bg-gray-100 p-1 dark:bg-dark-800">
      <button v-for="key in tabs" :key="key" type="button" :disabled="saving"
        :aria-pressed="key === tab" class="flex-1 rounded-lg px-2 py-2 text-sm font-medium transition"
        :class="tab === key ? 'bg-white text-primary-600 shadow-sm dark:bg-dark-700 dark:text-primary-400' : 'text-gray-500 dark:text-dark-300'"
        @click="tab = key">{{ t('orangePacket.' + key) }}</button>
    </div>
    <PacketRecords v-if="tab === 'records'" admin />
    <PacketSettings v-else-if="tab === 'settings'" @saving="saving = $event" />
    <div v-show="tab === 'send'">
    <form class="space-y-4" @submit.prevent="submit">
      <p class="text-sm text-gray-600 dark:text-dark-300">{{ t('orangePacket.hint') }}</p>
      <div class="grid grid-cols-2 gap-3">
        <label class="input-label">
          {{ t('orangePacket.amount') }}
          <input :value="amount" type="number" inputmode="decimal" required min="0.01"
            max="1000000" step="0.01" placeholder="10.00" class="input mt-1"
            :disabled="saving" @input="amount = ($event.target as HTMLInputElement).value" />
        </label>
        <label class="input-label">
          {{ t('orangePacket.shares') }}
          <input v-model.number="shares" type="number" inputmode="numeric" required min="1"
            max="10000" step="1" placeholder="10" class="input mt-1" :disabled="saving" />
        </label>
      </div>
      <p v-if="amount && shares && cents < shares" role="alert" class="text-sm text-red-500">
        {{ t('orangePacket.minimum') }}
      </p>
      <button type="submit" class="btn btn-primary w-full" :disabled="saving || loading || !valid">
        {{ t(saving ? 'orangePacket.pending' : 'orangePacket.create') }}
      </button>
    </form>
    <div class="mt-5 flex items-center justify-between border-t pt-4 dark:border-dark-700">
      <h4 class="font-semibold">{{ t('orangePacket.recent') }}</h4>
      <button type="button" class="btn btn-ghost p-2" :disabled="loading || saving"
        :aria-label="t('orangePacket.refresh')" :title="t('orangePacket.refresh')" @click="refresh">
        <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
      </button>
    </div>
    <p v-if="error" role="alert" class="py-2 text-sm text-red-500">{{ t(error) }}</p>
    <p v-else-if="!loading && !packets.length" class="py-3 text-center text-sm text-gray-500">
      {{ t('common.noData') }}
    </p>
    <ul class="mt-2 max-h-72 space-y-3 overflow-y-auto">
      <li v-for="p in packets" :key="p.code" class="rounded-xl border p-3 dark:border-dark-700"
        :class="{ 'border-orange-300 bg-orange-50/70 dark:bg-orange-950/20': p.code === latest }">
        <p v-if="p.code === latest" role="status" class="mb-2 text-sm font-medium text-orange-700 dark:text-orange-300">
          {{ t('orangePacket.created') }}
        </p>
        <div class="flex flex-wrap items-center justify-between gap-2 text-sm">
          <strong class="tabular-nums"><span v-if="p.id">#{{ p.id }} · </span>${{ (p.total_cents / 100).toFixed(2) }}</strong>
          <span>{{ t('orangePacket.progress', { used: p.shares - p.remaining, total: p.shares }) }}</span>
        </div>
        <div class="my-2 h-1 overflow-hidden rounded-full bg-gray-200 dark:bg-dark-700">
          <div class="h-full bg-orange-500" :style="{ width: ((p.shares - p.remaining) / p.shares) * 100 + '%' }" />
        </div>
        <p class="text-xs text-gray-500 dark:text-dark-300">{{ status(p) }}</p>
        <div class="mt-2 flex items-center gap-2">
          <code class="min-w-0 flex-1 select-all break-all text-xs">{{ p.code }}</code>
          <button v-if="p.remaining && Date.parse(p.expires_at) > now" type="button"
            class="btn btn-secondary shrink-0 p-2" :aria-label="t('orangePacket.copy')"
            :title="t('orangePacket.copy')" @click="copyToClipboard(p.code)">
            <Icon name="copy" size="sm" />
          </button>
        </div>
      </li>
    </ul>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { createPacket, recentPackets, type LuckyPacket } from './api/orange'
import PacketSettings from './PacketSettings.vue'
import PacketRecords from './PacketRecords.vue'
import { packetCents } from './packet'

const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const tabs = ['send', 'records', 'settings'] as const
const tab = ref<typeof tabs[number]>('send')
const visible = ref(false)
const saving = ref(false)
const loading = ref(false)
const amount = ref('')
const shares = ref<number | ''>('')
const packets = ref<LuckyPacket[]>([])
const error = ref('')
const latest = ref('')
const now = ref(Date.now())
const cents = computed(() => packetCents(amount.value))
const valid = computed(() => typeof shares.value === 'number' && Number.isInteger(shares.value) &&
  shares.value > 0 && shares.value <= 10000 && cents.value >= shares.value)
let pending: { cents: number, shares: number, key: string } | undefined

function status(p: LuckyPacket) {
  if (!p.remaining) return t('orangePacket.empty')
  const end = new Date(p.expires_at)
  if (end.getTime() <= now.value) return t('orangePacket.expired')
  return t('orangePacket.until', { time: end.toLocaleString(locale.value, { dateStyle: 'short', timeStyle: 'short' }) })
}

function open() {
  tab.value = 'send'
  visible.value = true
  latest.value = ''
  void refresh()
}

async function refresh() {
  if (loading.value || saving.value) return
  loading.value = true
  error.value = ''
  try {
    packets.value = await recentPackets()
    now.value = Date.now()
  } catch {
    error.value = 'orangePacket.loadFailed'
  } finally {
    loading.value = false
  }
}

async function submit() {
  if (!valid.value || saving.value || loading.value || !shares.value) return
  saving.value = true
  error.value = ''
  try {
    // 超时后重试同一笔创建请求时沿用原幂等键。
    if (!pending || pending.cents !== cents.value || pending.shares !== shares.value) {
      const key = globalThis.crypto?.randomUUID?.() ?? Date.now() + '-' + Math.random().toString(36).slice(2)
      pending = { cents: cents.value, shares: shares.value, key }
    }
    const p = await createPacket(pending.cents, pending.shares, pending.key)
    pending = undefined
    now.value = Date.now()
    packets.value = [p, ...packets.value.filter(item => item.code !== p.code)].slice(0, 20)
    latest.value = p.code
    amount.value = ''
    shares.value = ''
  } catch {
    error.value = 'orangePacket.failed'
  } finally {
    saving.value = false
  }
}
</script>
