<template>
  <div role="alert" class="rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-900/20 dark:text-red-300">
    <p>{{ t('orangeAdminUserKeys.loadFailed') }}</p>
    <button type="button" class="mt-2 underline" @click="emit('retry')">{{ t('orangeAdminUserKeys.retry') }}</button>
  </div>
</template>
<script setup lang="ts">
// Orange 特有：密钥配置读取失败时禁止展示可保存的空配置。
import { useI18n } from 'vue-i18n'
const { t } = useI18n()
const emit = defineEmits<{ (event: 'retry'): void }>()
</script>
