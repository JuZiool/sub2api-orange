<template>
  <div class="space-y-3 text-sm">
    <form v-if="admin" class="grid grid-cols-2 gap-2 sm:grid-cols-4" @submit.prevent="load(1)">
      <input v-model.trim="filters.id" :placeholder="t('orangePacket.number')" :aria-label="t('orangePacket.number')" class="input" pattern="#?[0-9]+" />
      <input v-model.trim="filters.email" :placeholder="t('orangePacket.email')" :aria-label="t('orangePacket.email')" class="input" />
      <select v-model="filters.source" class="input" :aria-label="t('orangePacket.source')">
        <option value="">{{ t('orangePacket.source') }}</option>
        <option value="admin">{{ t('orangePacket.admin') }}</option>
        <option value="user">{{ t('orangePacket.user') }}</option>
      </select>
      <select v-model="filters.state" class="input" :aria-label="t('orangePacket.state')">
        <option value="">{{ t('orangePacket.state') }}</option>
        <option v-for="(label, state) in states" :key="state" :value="state">{{ t('orangePacket.' + label) }}</option>
      </select>
      <div class="col-span-full flex justify-end gap-2">
        <button type="button" class="btn btn-ghost" @click="reset">{{ t('orangePacket.reset') }}</button>
        <button type="submit" class="btn btn-primary" :disabled="busy">{{ t('orangePacket.search') }}</button>
      </div>
    </form>
    <p v-if="error" class="text-red-500" role="alert">{{ t('orangePacket.loadError') }}</p>
    <p v-if="busy" class="animate-pulse text-center">…</p>
    <p v-else-if="!items.length && !error" class="py-6 text-center text-gray-500">{{ t('common.noData') }}</p>
    <article v-for="p in items" :key="p.id" class="rounded-xl border border-gray-200 p-4 dark:border-dark-700">
      <div class="flex flex-wrap items-center gap-2">
        <strong>#{{ p.id }}</strong>
        <span v-if="admin && p.source === 'admin'">{{ t('orangePacket.admin') }}</span>
        <button v-else-if="admin && p.email" type="button" class="break-all text-left text-primary-600 dark:text-primary-400"
          :title="t('orangePacket.copyEmail')" @click="copyToClipboard(p.email)">{{ p.email }}</button>
        <span class="ml-auto rounded-full px-2 py-1 text-xs font-medium"
          :class="p.state === 'open' ? 'bg-orange-100 text-orange-800' : 'bg-gray-100 text-gray-600'">{{ t('orangePacket.' + states[p.state]) }}</span>
      </div>
      <div class="my-3 flex flex-wrap items-baseline gap-x-4 gap-y-1 tabular-nums">
        <strong class="text-lg">{{ packetMoney(p.total_cents) }}</strong>
        <span>{{ t('orangePacket.progress', { used: p.used, total: p.shares }) }}</span>
        <span>{{ t('orangePacket.claimed') }} {{ packetMoney(p.claimed_cents) }}</span>
        <span v-if="p.refunded_cents" class="text-green-600">{{ t('orangePacket.returnedAmount') }} {{ packetMoney(p.refunded_cents) }}</span>
      </div>
      <div class="mb-3 h-1 overflow-hidden rounded bg-gray-100 dark:bg-dark-700">
        <div class="h-full bg-orange-500" :style="{ width: (100 * p.used / p.shares) + '%' }" />
      </div>
      <div class="flex flex-wrap items-center gap-2 text-xs">
        <span class="mr-auto text-gray-500 dark:text-dark-300">{{ t('orangePacket.expires') }} {{ date(p.expires_at) }}</span>
        <button v-if="p.state === 'open' && (!admin || p.source === 'admin')" type="button" class="btn btn-secondary px-2 py-1" @click="copyCode(p.id)">
          {{ t('orangePacket.copy') }}
        </button>
        <button type="button" class="btn btn-ghost px-2 py-1" :aria-expanded="detail?.id === p.id" @click="toggle(p.id)">
          {{ t(detail?.id === p.id ? 'orangePacket.collapse' : 'orangePacket.details') }}
        </button>
      </div>
      <div v-if="detail?.id === p.id" class="mt-3 space-y-2 border-t pt-3 dark:border-dark-700">
        <div class="text-xs">{{ t('orangePacket.sentAt') }} {{ date(detail.created_at) }}</div>
        <div v-if="detail.refunded_at" class="text-xs">{{ t('orangePacket.returnAt') }} {{ date(detail.refunded_at) }}</div>
        <code v-if="!admin && detail.code" class="block select-all break-all">{{ detail.code }}</code>
        <div v-if="admin && detail.claims?.length" class="max-h-64 overflow-auto">
          <table class="w-full text-left text-xs">
            <thead><tr><th>{{ t('orangePacket.recipient') }}</th><th>{{ t('orangePacket.claimAt') }}</th><th class="text-right">{{ t('orangePacket.claimAmount') }}</th></tr></thead>
            <tbody><tr v-for="claim in detail.claims" :key="claim.email + claim.claimed_at">
              <td class="py-2 pr-2"><button type="button" class="break-all text-left text-primary-600 dark:text-primary-400" :title="t('orangePacket.copyEmail')" @click="copyToClipboard(claim.email)">{{ claim.email || '—' }}</button></td>
              <td>{{ date(claim.claimed_at) }}</td><td class="text-right tabular-nums">{{ packetMoney(claim.cents) }}</td>
            </tr></tbody>
          </table>
        </div>
        <p v-else-if="admin">{{ t('orangePacket.noClaims') }}</p>
      </div>
    </article>
    <div class="flex items-center justify-between">
      <button type="button" class="btn btn-ghost" :disabled="page === 1 || busy" @click="load(page - 1)">{{ t('orangePacket.prev') }}</button>
      <button type="button" class="btn btn-ghost" :disabled="busy" @click="load(page)">{{ t('orangePacket.refresh') }}</button>
      <button type="button" class="btn btn-ghost" :disabled="!more || busy" @click="load(page + 1)">{{ t('orangePacket.next') }}</button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useClipboard } from '@/composables/useClipboard'
import { packetApi, type PacketRecord } from './api/orange'
import { packetMoney } from './packet'

const props = defineProps<{ admin?: boolean }>()
const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const states = { open: 'open', pending: 'pendingReturn', empty: 'claimedOut', expired: 'expiredState', returned: 'returned' }
const filters = reactive({ id: '', email: '', source: '', state: '' })
const items = ref<PacketRecord[]>([])
const page = ref(1)
const detail = ref<PacketRecord>()
const more = ref(false)
const busy = ref(false)
const error = ref(false)
const date = (value: string) => new Date(value).toLocaleString(locale.value)
let request = 0

onMounted(() => load(1))

function reset() {
  Object.assign(filters, { id: '', email: '', source: '', state: '' })
  void load(1)
}

async function load(n: number) {
  const seq = ++request
  busy.value = true
  error.value = false
  detail.value = undefined
  items.value = []
  try {
    const result = await packetApi.list(props.admin, { ...(props.admin ? filters : {}), page: n })
    if (seq !== request) return
    items.value = result.items
    more.value = result.more
    page.value = n
  } catch {
    if (seq === request) error.value = true
  } finally {
    if (seq === request) busy.value = false
  }
}

async function toggle(id: number) {
  const seq = ++request
  error.value = false
  if (detail.value?.id === id) {
    detail.value = undefined
    return
  }
  try {
    const result = await packetApi.detail(props.admin, id)
    if (seq !== request) return
    detail.value = result
    items.value = items.value.map(p => p.id === id ? result : p)
  } catch {
    if (seq === request) error.value = true
  }
}

async function copyCode(id: number) {
  error.value = false
  try {
    const code = props.admin ? await packetApi.adminCode(id) : (await packetApi.detail(false, id)).code
    if (code) await copyToClipboard(code)
    else await load(page.value)
  } catch {
    error.value = true
  }
}
</script>
