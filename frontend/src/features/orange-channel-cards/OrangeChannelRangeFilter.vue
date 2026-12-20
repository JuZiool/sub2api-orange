<template>
  <div class="inline-flex rounded-lg border border-gray-200 bg-white p-0.5 shadow-sm dark:border-dark-600 dark:bg-dark-800" role="group" :aria-label="t('channelMonitorV2.timeRange')">
    <button
      v-for="{ range } in channelRanges"
      :key="range"
      type="button"
      class="min-w-12 rounded-md px-2 py-1.5 text-xs font-semibold tabular-nums transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary-500"
      :class="modelValue === range
        ? 'bg-primary-700 text-white dark:bg-primary-600'
        : 'text-gray-600 hover:bg-primary-50 dark:text-gray-300 dark:hover:bg-dark-700'"
      :aria-pressed="modelValue === range"
      @click="$emit('update:modelValue', range)"
    >{{ t('channelMonitorV2.ranges.' + range) }}</button>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { MonitorRange } from '@/api/channelMonitorV2'
import { channelRanges } from './orangeChannelRanges'

defineProps<{ modelValue: MonitorRange }>()
defineEmits<{ 'update:modelValue': [value: MonitorRange] }>()
const { t } = useI18n()
</script>
