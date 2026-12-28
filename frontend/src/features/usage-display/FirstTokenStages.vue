<!-- Orange 特有：两端共用同一组分段与占比，个人页附逐项说明。 -->
<template>
  <div v-if="breakdown.stages.length" class="my-3 flex h-2 overflow-hidden rounded-full bg-slate-700" aria-hidden="true">
    <div v-for="s in breakdown.stages" :key="s.key" :class="s.color" :style="{ width: s.percent + '%' }"></div>
  </div>
  <div v-for="s in breakdown.stages" :key="s.key" :class="admin ? 'py-0.5' : 'py-1'">
    <div class="flex items-center gap-2 tabular-nums">
      <span class="h-2 w-2 shrink-0 rounded-full" :class="s.color"></span>
      <span class="min-w-0 grow">
        {{ t((legacy ? 'orangeFirstToken.legacy.' : 'orangeFirstToken.') + s.key) }}
        <span v-if="s.key === breakdown.longest" class="ml-1 inline-block rounded bg-amber-400/15 px-1.5 text-[11px] font-medium text-amber-200">
          {{ t('orangeFirstToken.longest') }}
        </span>
      </span>
      <span class="shrink-0 font-medium text-white">{{ formatSeconds(s.ms) }}</span>
      <span class="w-12 shrink-0 text-right text-slate-400">{{ s.ms == null || !breakdown.totalMs ? '—' : s.percent.toFixed(1) + '%' }}</span>
    </div>
    <p v-if="!admin" class="ml-4 text-xs leading-4 text-slate-300">
      {{ t('orangeFirstToken.explain.' + (legacy && s.key === 'prepare' ? 'legacyPrepare' : s.key)) }}
    </p>
  </div>
  <p v-if="admin && breakdown.mixed" class="mt-1 text-slate-300">
    {{ t('orangeFirstToken.retryNote') }}
  </p>
  <p v-if="breakdown.incomplete" class="mt-1 text-amber-200">
    {{ t('orangeFirstToken.incomplete') }}
  </p>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatSeconds } from './firstToken'
import type { FirstTokenBreakdown } from './firstTokenBreakdown'

const props = defineProps<{ breakdown: FirstTokenBreakdown; admin: boolean }>()
const { t } = useI18n()
const legacy = computed(() => props.breakdown.preForwardMs == null)
</script>
