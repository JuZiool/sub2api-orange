<template>
  <form class="space-y-4" @submit.prevent="save">
    <p v-if="!ready && error" role="alert" class="text-sm text-red-500">{{ t(error) }}</p>
    <fieldset v-else :disabled="!ready || saving" class="space-y-4">
      <label class="flex cursor-pointer items-center justify-between gap-3 font-medium">
        {{ t('orangePacket.enabled') }}
        <input v-model="enabled" type="checkbox" class="h-5 w-5 rounded accent-primary-500" />
      </label>
      <p class="text-sm text-gray-500 dark:text-dark-300">{{ t('orangePacket.configHelp') }}</p>
      <label class="input-label block">{{ t('orangePacket.max') }}
        <input :value="maxAmount" type="number" class="input mt-1" required min="0.01" max="1000000" step="0.01"
          @input="maxAmount = ($event.target as HTMLInputElement).value" />
      </label>
      <label class="input-label block">{{ t('orangePacket.daily') }}
        <input :value="daily" type="number" class="input mt-1" required min="0.01" max="1000000" step="0.01"
          @input="daily = ($event.target as HTMLInputElement).value" />
      </label>
      <label class="input-label block">{{ t('orangePacket.maxShares') }}
        <input v-model.number="shares" type="number" class="input mt-1" required min="1" max="10000" step="1" />
      </label>
      <p v-if="error" role="alert" class="text-sm text-red-500">{{ t(error) }}</p>
      <button class="btn btn-primary w-full" type="submit">{{ t('orangePacket.save') }}</button>
    </fieldset>
  </form>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { packetApi } from './api/orange'
import { packetCents } from './packet'

const { t } = useI18n()
const app = useAppStore()
const emit = defineEmits<{ saving: [boolean] }>()
const ready = ref(false)
const enabled = ref(false)
const maxAmount = ref('')
const daily = ref('')
const shares = ref(0)
const error = ref('')
const saving = ref(false)

onMounted(async () => {
  try {
    const cfg = await packetApi.settings()
    enabled.value = cfg.enabled
    maxAmount.value = (cfg.max_cents / 100).toFixed(2)
    daily.value = (cfg.daily_cents / 100).toFixed(2)
    shares.value = cfg.max_shares
    ready.value = true
  } catch {
    error.value = 'orangePacket.loadError'
  }
})

async function save() {
  if (!ready.value || saving.value) return
  const max = packetCents(maxAmount.value)
  const cap = packetCents(daily.value)
  if (!max || cap < max || !Number.isInteger(shares.value) || shares.value < 1 || shares.value > 10000) {
    error.value = 'orangePacket.invalid'
    return
  }
  saving.value = true
  emit('saving', true)
  error.value = ''
  try {
    await packetApi.save({ enabled: enabled.value, max_cents: max, daily_cents: cap, max_shares: shares.value })
    app.showSuccess(t('orangePacket.saved'))
  } catch {
    error.value = 'orangePacket.saveError'
  } finally {
    saving.value = false
    emit('saving', false)
  }
}
</script>
