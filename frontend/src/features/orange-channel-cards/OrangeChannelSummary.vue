<template>
  <div role="group" :aria-label="t('channelMonitorV2.summaryAria')" class="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-gray-600 dark:text-gray-300">
    <strong class="text-primary-700 dark:text-primary-300">{{ t('orangeChannelCards.overall') }}</strong>
    <span v-for="(label, key) in labels" :key="key" class="whitespace-nowrap">
      {{ t('orangeChannelCards.' + label) }}
      <b class="ml-1 tabular-nums text-gray-900 dark:text-white">{{ values[key] }}</b>
    </span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorSnapshot } from '@/api/channelMonitorV2'
import { metricsFor } from './orangeChannelCardsFormat'

const props = defineProps<{ snapshot: MonitorSnapshot }>()
const { t } = useI18n()
const labels = { success: 'successRate', cache: 'cacheRate', ttft: 'averageTtft' }
// 使用已按权限汇总的快照。普通用户的请求数会被脱敏，以趋势桶判定有无样本。
const values = computed(() => metricsFor({ ...props.snapshot, buckets: props.snapshot.trend }))
</script>
