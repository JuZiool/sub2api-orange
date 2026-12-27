<template>
  <section class="space-y-2 border-t border-gray-200 pt-3 text-xs dark:border-dark-500">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <strong>{{ t('oc.traffic') }}</strong>
      <div class="flex gap-2">
        <button v-for="n in [24, 168]" :key="n" type="button" :aria-pressed="hours === n"
          class="rounded-md border px-2 py-1 dark:border-dark-500"
          :class="hours === n ? 'text-primary-600 bg-primary-50 dark:bg-primary-900/20' : ''"
          @click="load(n)">{{ t(n === 24 ? 'oc.day' : 'oc.week') }}</button>
      </div>
    </div>
    <p v-if="failed" role="alert">{{ t('oc.failed') }}</p>
    <p v-else-if="busy">{{ t('oc.loading') }}</p>
    <div v-else-if="rows" class="space-y-2 tabular-nums">
      <div v-if="total.raw" class="rounded-lg bg-primary-50 px-3 py-2 dark:bg-primary-900/20">
        <div class="flex flex-wrap justify-between gap-1">
          <span>{{ size(total.raw) }} → {{ size(total.sent) }}</span>
          <strong class="text-primary-700 dark:text-primary-300">{{ t('oc.saved') }} {{ size(total.saved) }} · {{ total.percent }}</strong>
        </div>
        <div class="mt-2 h-1.5 overflow-hidden rounded-full bg-primary-100 dark:bg-dark-600">
            <div class="h-full rounded-full bg-primary-500" :style="{ width: (total.saved / total.raw * 100) + '%' }"></div>
        </div>
      </div>
      <p v-else>{{ t('oc.empty') }}</p>
      <div v-for="row in measured" :key="row.encoding" class="flex flex-wrap justify-between gap-1">
        <span>{{ t('oc.' + row.encoding) }} × {{ row.count }}</span>
        <span>{{ size(row.raw) }} → {{ size(row.sent) }} · {{ summarize([row]).percent }}</span>
      </div>
      <p>{{ t('oc.samples', total) }}</p>
    </div>
    <p class="leading-5 text-gray-500 dark:text-dark-300">{{ t('oc.scope') }}</p>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { compressionAPI } from '@/api/orange'
import { formatBodySize } from '@/features/usage-display/firstToken'
import { summarize, type StatsRow } from './types'

const { t } = useI18n()
const props = defineProps<{ accountId: number }>()
const hours = ref(0)
const busy = ref(false)
const failed = ref(false)
const rows = ref<StatsRow[]>()
const measured = computed(() => rows.value?.filter(row => row.encoding !== 'excluded'))
const total = computed(() => summarize(rows.value ?? []))
const size = (n: number) => n >= 2 ** 30 ? (n / 2 ** 30).toFixed(2) + ' GiB' : formatBodySize(n)
let pending: AbortController | undefined
async function load(n: number) {
  pending?.abort()
  const controller = pending = new AbortController()
  busy.value = true
  failed.value = false
  hours.value = n
  try {
    const result = await compressionAPI(props.accountId).stats(n, controller.signal)
    if (!controller.signal.aborted) rows.value = result
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    if (!controller.signal.aborted) busy.value = false
  }
}
onBeforeUnmount(() => pending?.abort())
</script>
