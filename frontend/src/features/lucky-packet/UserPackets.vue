<template>
  <div v-if="limits?.enabled || limits?.has_history || pending || loadFailed" class="packet-actions flex flex-wrap justify-end gap-2">
    <button v-if="limits?.enabled || pending" type="button" class="btn btn-sm min-h-9 gap-1.5 bg-white px-2.5 text-primary-700 shadow-sm hover:bg-primary-50" @click="openSend">
      <Icon name="gift" size="sm" />{{ t('orangePacket.send') }}
    </button>
    <button type="button" class="btn btn-sm min-h-9 border border-white/50 bg-white/10 px-2.5 text-white hover:bg-white/20" @click="openMine">
      {{ t('orangePacket.mine') }}
    </button>
    <BaseDialog :show="dialog === 'mine'" :title="t('orangePacket.mine')" @close="dialog = ''">
      <PacketRecords v-if="dialog === 'mine'" />
    </BaseDialog>
    <BaseDialog :show="dialog === 'send'" :title="t('orangePacket.send')" :show-close-button="!saving"
      :close-on-escape="!saving" @close="dialog = ''">
      <div class="space-y-4">
        <div v-if="sent" class="space-y-3 rounded-xl bg-orange-50 p-4 text-center dark:bg-orange-950/30" role="status">
          <h3 class="font-semibold text-orange-700 dark:text-orange-300">{{ t('orangePacket.success', { id: sent }) }}</h3>
          <template v-if="receipt?.code">
            <code class="block select-all break-all text-sm">{{ receipt.code }}</code>
            <p class="text-xs">{{ t('orangePacket.until', { time: new Date(receipt.expires_at).toLocaleString(locale) }) }}</p>
            <button type="button" class="btn btn-primary w-full" @click="copyToClipboard(receipt.code)">{{ t('orangePacket.copy') }}</button>
          </template>
          <p v-else>{{ t('orangePacket.checkSent') }}</p>
          <button type="button" class="btn btn-ghost w-full" @click="openMine">{{ t('orangePacket.mine') }}</button>
        </div>
        <template v-else>
          <div class="rounded-xl bg-gray-50 p-4 dark:bg-dark-800">
            <div class="flex justify-between font-semibold">
              <span>{{ t('orangePacket.balance') }}</span><span>${{ balance.toFixed(2) }}</span>
            </div>
            <p v-if="limits" class="mt-2 text-xs text-gray-500 dark:text-dark-300">
              {{ t('orangePacket.available', { amount: packetMoney(limits.available_cents), max: packetMoney(limits.max_cents), shares: limits.max_shares }) }}
            </p>
          </div>
          <p class="text-sm text-gray-600 dark:text-dark-300">{{ t('orangePacket.notice') }}</p>
          <form v-if="!review && !pending && limits" class="space-y-4" @submit.prevent="review = valid">
            <div class="grid grid-cols-2 gap-3">
              <label class="input-label">{{ t('orangePacket.amount') }}
                <input :value="amount" type="number" inputmode="decimal" class="input mt-1" min="0.01" step="0.01" required
                  placeholder="10.00" @input="amount = ($event.target as HTMLInputElement).value; error = ''" />
              </label>
              <label class="input-label">{{ t('orangePacket.shares') }}
                <input v-model.number="shares" type="number" inputmode="numeric" class="input mt-1" min="1" step="1" required placeholder="5" @input="error = ''" />
              </label>
            </div>
            <p v-if="validation" class="text-sm text-red-500" role="alert">{{ t(validation) }}</p>
            <button class="btn btn-primary w-full" type="submit" :disabled="!valid">{{ t('orangePacket.review') }}</button>
          </form>
          <div v-else-if="review || pending" class="space-y-3">
            <p v-if="pending && !saving" class="font-semibold">{{ packetMoney(pending.cents) }} · {{ t('orangePacket.shares') }} {{ pending.shares }}</p>
            <p v-else class="font-semibold">{{ t('orangePacket.deduct', {
              amount: packetMoney(pending?.cents ?? cents), shares: pending?.shares ?? shares,
              balance: '$' + (balance - (pending?.cents ?? cents) / 100).toFixed(2)
            }) }}</p>
            <p class="text-sm text-orange-700 dark:text-orange-300">{{ t('orangePacket.warning') }}</p>
            <button type="button" class="btn btn-primary w-full" :disabled="saving || (!pending && !valid)" @click="submit">
              {{ t(saving ? 'orangePacket.pending' : pending ? 'orangePacket.retry' : 'orangePacket.confirm') }}
            </button>
            <p v-if="!pending && validation" class="text-sm text-red-500">{{ t(validation) }}</p>
            <button v-if="!pending" type="button" class="btn btn-ghost w-full" :disabled="saving" @click="review = false">{{ t('orangePacket.back') }}</button>
          </div>
          <p v-if="error" class="text-sm text-red-500" role="alert">{{ t(error) }}</p>
        </template>
      </div>
    </BaseDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { useAuthStore } from '@/stores/auth'
import { packetApi, type PacketLimits, type PacketRecord } from './api/orange'
import { packetCents, packetMoney, packetCreateError } from './packet'
import PacketRecords from './PacketRecords.vue'

const { t, locale } = useI18n()
const { copyToClipboard } = useClipboard()
const auth = useAuthStore()
const emit = defineEmits<{ changed: [] }>()
const limits = ref<PacketLimits>()
const dialog = ref('')
const loadFailed = ref(false)
const saving = ref(false)
const review = ref(false)
const error = ref('')
const amount = ref('')
const shares = ref<number | ''>('')
const sent = ref(0)
const receipt = ref<PacketRecord>()
const balance = computed(() => auth.user?.balance ?? 0)
const cents = computed(() => packetCents(amount.value))
const validation = computed(() => {
  const cap = limits.value
  if (!cap?.enabled) return 'orangePacket.closed'
  if (amount.value && (!cents.value || cents.value < Number(shares.value))) return 'orangePacket.minimum'
  if (cents.value / 100 > balance.value) return 'orangePacket.insufficient'
  if (cents.value > Math.min(cap.max_cents, cap.available_cents) || Number(shares.value) > cap.max_shares) return 'orangePacket.limited'
  return ''
})
const valid = computed(() => !validation.value && cents.value > 0 && Number.isInteger(shares.value) && Number(shares.value) > 0)
type Attempt = { cents: number; shares: number; key: string }
const pending = ref<Attempt>()
const storageKey = 'orange-packet-request-' + auth.user?.id

// 只暂存请求参数，网络中断或刷新页面仍使用原键，不在浏览器持久存储分享码。
function remember(attempt?: Attempt) {
  pending.value = attempt
  try {
    if (attempt) sessionStorage.setItem(storageKey, JSON.stringify(attempt))
    else sessionStorage.removeItem(storageKey)
  } catch { /* 禁用浏览器存储时仍可在本页重试。 */ }
}

onMounted(() => {
  if (!auth.user?.id) return
  try {
    const previous = JSON.parse(sessionStorage.getItem(storageKey) || 'null')
    if (previous?.key && previous.cents > 0 && previous.shares > 0) pending.value = previous
  } catch { remember() }
  void refresh()
})

async function refresh() {
  try {
    limits.value = await packetApi.limits()
    loadFailed.value = false
  } catch {
    loadFailed.value = true
    if (limits.value) limits.value.enabled = false
  }
}

function openSend() {
  review.value = false
  sent.value = 0
  receipt.value = undefined
  error.value = pending.value ? 'orangePacket.uncertain' : ''
  dialog.value = 'send'
  void refresh()
}

function openMine() {
  dialog.value = 'mine'
  void refresh()
  void auth.refreshUser().catch(() => {})
  emit('changed')
}

async function submit() {
  if (saving.value || (!pending.value && (!review.value || !valid.value))) return
  const attempt = pending.value ?? { cents: cents.value, shares: Number(shares.value),
    key: globalThis.crypto?.randomUUID?.() ?? Date.now() + '-' + Math.random().toString(36).slice(2) }
  remember(attempt)
  saving.value = true
  error.value = ''
  try {
    const result = await packetApi.send(attempt.cents, attempt.shares, attempt.key)
    sent.value = result.id
    remember()
    amount.value = ''
    shares.value = ''
    review.value = false
    emit('changed')
    void auth.refreshUser().catch(() => {})
    void refresh()
    // 发出成功后读取分享码失败时只能查看原单，不能重新扣费。
    receipt.value = await packetApi.detail(false, result.id).catch(() => undefined)
  } catch (e) {
    error.value = packetCreateError((e as { reason?: string }).reason)
    if (error.value !== 'orangePacket.uncertain') {
      remember()
      review.value = false
      void refresh()
    }
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.packet-actions {
  margin: 1rem -0.5rem -1rem;
}

@container (min-width: 40rem) {
  .packet-actions {
    position: absolute;
    right: 1rem;
    bottom: 1rem;
    margin: 0;
  }
}
</style>
