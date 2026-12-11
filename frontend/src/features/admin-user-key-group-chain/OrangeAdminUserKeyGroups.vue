<template>
  <div ref="root" class="flex flex-col gap-2" :aria-busy="saving" data-test="orange-admin-key-groups">
    <div v-if="chain?.mode === 'aggregate'" class="space-y-2">
      <span class="text-xs font-medium text-primary-600">{{ t('orangeAdminUserKeys.aggregate') }}</span>
      <div v-for="(entry, index) in chain.members" :key="`${row.id}-${index}-${pickerEpoch}`" class="flex flex-wrap items-center gap-2">
        <AggregateGroupPriorityPicker :key-id="row.id" :group-id="entry.group_id" :group-name="entry.group?.name ?? `#${entry.group_id}`" :priority="index + 1" :count="chain.members.length" :disabled="saving" @change="priority(index, $event)" />
        <AggregateGroupPicker :row="row" :entry="{ ...entry, group: entry.group ?? undefined }" :group-index="index" :group-ids="groupIds" :group-options="options" :user-group-rates="rates" :disabled="saving" @select="replace(index, $event)" />
        <span v-if="entry.state !== 'available'" class="text-xs text-amber-600">{{ t(`orangeAdminUserKeys.states.${entry.state}`) }}</span>
      </div>
    </div>
    <template v-else>
      <fieldset :disabled="saving"><slot /></fieldset>
      <span v-if="chain?.members[0] && chain.members[0].state !== 'available'" class="text-xs text-amber-600">#{{ chain.members[0].group_id }} · {{ t(`orangeAdminUserKeys.states.${chain.members[0].state}`) }}</span>
      <div class="flex flex-wrap items-center gap-2 text-xs">
        <span class="rounded bg-amber-50 px-1.5 py-0.5 text-amber-700 dark:bg-amber-900/25 dark:text-amber-300">{{ t('orangeAdminUserKeys.fallback') }}</span>
        <GroupBadge v-if="fallback?.group" :name="fallback.group.name" :platform="fallback.group.platform" :subscription-type="fallback.group.subscription_type" :rate-multiplier="fallback.group.rate_multiplier" :user-rate-multiplier="rates[fallback.group.id]" :peak-rate-enabled="fallback.group.peak_rate_enabled" :peak-start="fallback.group.peak_start" :peak-end="fallback.group.peak_end" :peak-rate-multiplier="fallback.group.peak_rate_multiplier" />
        <span v-else class="text-gray-400">{{ fallback ? `#${fallback.group_id}` : t('keys.noFallbackGroup') }}</span>
        <select :value="fallback?.group_id ?? 0" :aria-label="t('orangeAdminUserKeys.chooseFallback')" class="max-w-64 rounded border border-gray-200 bg-white px-2 py-1 text-xs dark:border-dark-600 dark:bg-dark-800" :disabled="saving || !chain?.primary_group_id" @change="chooseFallback">
          <option :value="0">{{ t('keys.noFallbackGroup') }}</option>
          <option v-for="option in fallbackOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
          <option v-if="fallback && !fallbackOptions.some((option) => option.value === fallback?.group_id)" :value="fallback.group_id" disabled>{{ fallback.group?.name ?? `#${fallback.group_id}` }}</option>
        </select>
        <span v-if="fallback && fallback.state !== 'available'" class="text-amber-600">{{ t(`orangeAdminUserKeys.states.${fallback.state}`) }}</span>
      </div>
    </template>
    <button type="button" class="w-fit text-xs text-primary-600 hover:underline disabled:opacity-50" :disabled="saving || !chain" @click="editorOpen = true">{{ t('orangeAdminUserKeys.edit') }}</button>
    <OrangeAdminKeyGroupEditor v-if="editorOpen" :show="editorOpen" :row="row" :saving="saving" @close="editorOpen = false" @save="saveEditor" />
  </div>
</template>

<script setup lang="ts">
// Orange 特有：分组区只负责管理员操作，原主组按钮通过插槽保留。
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ApiKey } from '@/types'
import GroupBadge from '@/components/common/GroupBadge.vue'
import AggregateGroupPicker from '@/features/key-group-chain/AggregateGroupPicker.vue'
import AggregateGroupPriorityPicker from '@/features/key-group-chain/AggregateGroupPriorityPicker.vue'
import { moveAggregateGroupToPriority, replaceAggregateGroupAtPriority } from '@/features/key-group-chain/chain'
import OrangeAdminKeyGroupEditor from './OrangeAdminKeyGroupEditor.vue'
import { useAdminUserKeyGroups } from './useAdminUserKeyGroups'
import type { AdminChainMode } from './types'

const props = defineProps<{ apiKey: ApiKey }>()
const emit = defineEmits<{ (event: 'refresh'): void }>()
const { t } = useI18n()
const { row, chain, rates, options, saving, save } = useAdminUserKeyGroups(() => props.apiKey, () => emit('refresh'))
const editorOpen = ref(false)
const root = ref<HTMLElement | null>(null)
const pickerEpoch = ref(0)
const closePickers = (event: Event) => {
  if (event.target === document || (event.target instanceof Element && root.value && event.target.contains(root.value))) pickerEpoch.value++
}
onMounted(() => window.addEventListener('scroll', closePickers, true))
onUnmounted(() => window.removeEventListener('scroll', closePickers, true))
const groupIds = computed(() => chain.value?.members.map((member) => member.group_id) ?? [])
const fallback = computed(() => chain.value?.mode === 'fallback' ? chain.value.members[1] : undefined)
const fallbackOptions = computed(() => {
  const primary = chain.value?.members[0]?.group
  return options.value.filter((option) => option.value !== chain.value?.primary_group_id && primary && option.platform === primary.platform && option.subscriptionType === primary.subscription_type)
})
function priority(index: number, target: number) {
  const ids = moveAggregateGroupToPriority(groupIds.value, index, target - 1)
  if (ids) void save('aggregate', ids)
}
function replace(index: number, id: number) {
  const ids = replaceAggregateGroupAtPriority(groupIds.value, index, id)
  if (ids && ids.some((value, position) => value !== groupIds.value[position])) void save('aggregate', ids)
}
function chooseFallback(event: Event) {
  const select = event.target as HTMLSelectElement
  const id = Number(select.value)
  select.value = String(fallback.value?.group_id ?? 0)
  const primary = chain.value?.primary_group_id
  if (!primary || id === (fallback.value?.group_id ?? 0)) return
  void save(id ? 'fallback' : 'none', id ? [primary, id] : [primary])
}
async function saveEditor(mode: AdminChainMode, ids: number[], revision: string) {
  if (await save(mode, ids, revision)) editorOpen.value = false
}
</script>
