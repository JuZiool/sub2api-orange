<!-- Orange 特有：两端共用同一组分段与占比，个人页附逐项说明。 -->
<template>
  <div class="my-3 flex h-2 overflow-hidden rounded-full bg-slate-700" aria-hidden="true">
    <div v-for="s in stages" :key="s.key" :class="s.color" :style="{ width: s.percent + '%' }"></div>
  </div>
  <div v-for="s in stages" :key="s.key" :class="admin ? 'py-0.5' : 'py-1'">
    <div class="flex items-center gap-2 tabular-nums">
      <span class="h-2 w-2 shrink-0 rounded-full" :class="s.color"></span>
      <span class="grow">
        {{ t('orangeFirstToken.' + s.key) }}
        <span v-if="s.key === longest" class="ml-1 inline-block rounded bg-amber-400/15 px-1.5 text-[11px] font-medium text-amber-200">
          {{ t('orangeFirstToken.longest') }}
        </span>
      </span>
      <span class="shrink-0 font-medium text-white">{{ formatSeconds(s.ms) }}</span>
      <span class="w-12 shrink-0 text-right text-slate-400">{{ s.ms == null || !detail.first_token_ms ? '—' : s.percent.toFixed(1) + '%' }}</span>
    </div>
    <p v-if="!admin" class="ml-4 text-xs leading-4 text-slate-300">
      {{ t('orangeFirstToken.explain.' + s.key) }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { firstTokenStages, formatSeconds, type FirstTokenDetail, type FirstTokenTiming } from './firstToken'

const props = defineProps<{ detail: FirstTokenTiming | FirstTokenDetail; admin: boolean }>()
const { t } = useI18n()
const stages = computed(() => firstTokenStages(props.detail))
const longest = computed(() => {
  if (props.admin || stages.value.some(s => s.ms == null || s.key === 'unknown')) return
  const max = Math.max(...stages.value.map(s => s.ms ?? 0))
  const matches = stages.value.filter(s => s.ms === max)
  return max > 0 && matches.length === 1 ? matches[0].key : undefined
})
</script>
