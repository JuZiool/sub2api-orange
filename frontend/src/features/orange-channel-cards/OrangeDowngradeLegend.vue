<template>
  <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
    <span>{{ t('orangeChannelCards.check.legend') }}</span>
    <span v-for="(color, state) in checkColors" :key="state" class="inline-flex items-center gap-1.5">
      <i :class="color" class="h-2 w-2 rounded-sm" />{{ t('orangeChannelCards.check.' + state) }}
    </span>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { checkColors } from './orangeDowngradeTimelineFormat'
const { t } = useI18n()
</script>
