<template>
  <ChannelStatusV1View v-if="isV1" />
  <!-- Orange 特有：V2 模式挂载分组状态卡片；V1 开关开启时保持上游旧版页面。 -->
  <OrangeChannelCardsPage v-else />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { isChannelMonitorV1Mode } from '@/utils/featureFlags'
import ChannelStatusV1View from './ChannelStatusV1View.vue'
import OrangeChannelCardsPage from '@/features/orange-channel-cards/OrangeChannelCardsPage.vue'

const isV1 = computed(() => isChannelMonitorV1Mode())
</script>
