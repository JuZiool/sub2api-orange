<template>
  <td class="whitespace-nowrap px-3 py-3 text-gray-500 dark:text-gray-400">
    <time v-if="startedAt" :datetime="startedAt">{{ new Date(startedAt).toLocaleString() }}</time>
    <span v-else>—</span>
    <div v-if="durationMs != null" class="mt-1 text-xs tabular-nums">
      {{ t('orangeDowngradeTest.duration', { seconds: durationMs / 1000 }) }}
    </div>
  </td>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineProps<{ startedAt?: string; durationMs?: number }>()
const { t } = useI18n()
</script>
