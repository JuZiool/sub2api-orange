<template>
  <label class="flex cursor-pointer items-start gap-2 text-sm text-gray-700 dark:text-gray-300 sm:col-span-2">
    <input v-model="enabled" type="checkbox" class="mt-1" />
    <span>
      {{ t('orangePurchaseGuide.enable') }}
      <span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">{{ t('orangePurchaseGuide.hint') }}</span>
    </span>
  </label>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

const enabled = defineModel<boolean>()
const { t } = useI18n()
</script>
