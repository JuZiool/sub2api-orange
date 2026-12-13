<template>
  <div class="relative h-48">
    <!-- 保留尺寸而非 display:none；刷新时旧图表不可见，也不能交互。 -->
    <div class="h-full" :class="{ invisible: loading }" :inert="loading || undefined">
      <Line :data="data" :options="options" update-mode="none" />
    </div>
    <div v-if="loading" class="absolute inset-0 flex items-center justify-center">
      <LoadingSpinner />
    </div>
  </div>
</template>

<script setup lang="ts">
import type { ChartData, ChartOptions } from 'chart.js'
import { Line } from 'vue-chartjs'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'

defineProps<{
  data: ChartData<'line'>
  options: ChartOptions<'line'>
  loading?: boolean
}>()
</script>
