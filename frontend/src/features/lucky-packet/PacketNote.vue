<template>
  <div v-if="packetId" class="mt-1 flex items-center justify-end gap-1 text-xs font-medium text-red-600 dark:text-red-400 md:justify-start">
    <Icon name="gift" size="sm" aria-hidden="true" />
    <span>{{ t('orangePacket.title') }} #{{ packetId }}</span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { packetType } from './packet'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{ row: { type: string; status: string; notes?: string | null } }>()
const { t } = useI18n()

// 只识别 orange_lucky_packet.go 写入的流水备注，保留编号以便核对同一批发放。
const packetId = computed(() => {
  const { type, status, notes } = props.row
  if (status !== 'used') return null
  if (packetType(type)) return /^(?:发出拼手气红包|领取拼手气红包|拼手气红包退回) #([1-9]\d*)$/.exec(notes ?? '')?.[1]
  if (type !== 'admin_balance') return null
  return /^拼手气红包 #([1-9]\d*)$/.exec(notes ?? '')?.[1]
})
</script>
