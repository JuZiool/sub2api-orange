<template>
  <section class="space-y-4" aria-labelledby="iq-groups-heading">
    <header class="flex flex-wrap items-end justify-between gap-3">
      <div>
        <h2 id="iq-groups-heading" class="text-base font-semibold text-gray-900 dark:text-white">{{ t('orangeIQTest.groups.title') }}</h2>
        <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('orangeIQTest.groups.description') }}</p>
      </div>
      <div class="flex items-center gap-2">
        <span class="text-sm font-medium text-gray-600 dark:text-gray-300">{{ t('orangeIQTest.groups.selected', { count: selected.length }) }}</span>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="!selected.length || loading" @click="emit('update:selected', [])">
          {{ t('orangeIQTest.actions.clear') }}
        </button>
      </div>
    </header>

    <div class="grid gap-3 sm:grid-cols-[minmax(12rem,1fr)_minmax(9rem,14rem)_auto]">
      <label>
        <span class="input-label">{{ t('orangeIQTest.groups.search') }}</span>
        <input v-model="search" class="input w-full" type="search" maxlength="100" />
      </label>
      <label>
        <span class="input-label">{{ t('orangeIQTest.groups.platform') }}</span>
        <select v-model="platform" class="input w-full">
          <option value="">{{ t('orangeIQTest.groups.allPlatforms') }}</option>
          <option v-for="item in platforms" :key="item" :value="item">{{ item }}</option>
        </select>
      </label>
      <div class="flex items-end gap-2">
        <button type="button" class="btn btn-secondary btn-sm" :disabled="loading" @click="emit('reload')">{{ t('orangeIQTest.actions.refresh') }}</button>
        <button type="button" class="btn btn-secondary btn-sm" :disabled="!filtered.length || loading" @click="toggleVisible">{{ allVisibleSelected ? t('orangeIQTest.groups.clearVisible') : t('orangeIQTest.groups.selectVisible') }}</button>
      </div>
    </div>

    <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
    <div v-if="loading" class="py-10 text-center text-sm text-gray-500">{{ t('orangeIQTest.groups.loading') }}</div>
    <div v-else class="overflow-x-auto border-y border-gray-200 dark:border-dark-700">
      <table class="w-full min-w-[680px] text-left text-sm">
        <thead class="bg-gray-50 text-xs uppercase text-gray-500 dark:bg-dark-800 dark:text-gray-400">
          <tr>
            <th class="w-10 px-3 py-2"></th>
            <th class="px-3 py-2">{{ t('orangeIQTest.groups.name') }}</th>
            <th class="px-3 py-2">{{ t('orangeIQTest.groups.platform') }}</th>
            <th class="px-3 py-2">{{ t('orangeIQTest.groups.models') }}</th>
            <th class="px-3 py-2 text-right">{{ t('orangeIQTest.groups.accounts') }}</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
          <tr v-for="group in filtered" :key="group.id" class="hover:bg-gray-50 dark:hover:bg-dark-800/60">
            <td class="px-3 py-2.5">
              <input type="checkbox" :checked="selectedIds.has(group.id)" :disabled="!selectedIds.has(group.id) && selected.length >= MAX_GROUPS" :aria-label="`${group.name} (${group.id})`" @change="toggle(group)" />
            </td>
            <td class="px-3 py-2.5">
              <span class="font-medium text-gray-900 dark:text-white">{{ group.name }}</span>
              <span class="ml-2 text-xs text-gray-500">#{{ group.id }}</span>
            </td>
            <td class="px-3 py-2.5">{{ group.platform }}</td>
            <td class="px-3 py-2.5 text-gray-500">{{ modelCount(group) }}</td>
            <td class="px-3 py-2.5 text-right tabular-nums text-gray-500">{{ group.active_account_count ?? group.account_count ?? '—' }}</td>
          </tr>
          <tr v-if="!filtered.length">
            <td colspan="5" class="px-3 py-10 text-center text-sm text-gray-500">{{ t('orangeIQTest.groups.empty') }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="selected.length >= MAX_GROUPS" class="text-xs text-amber-700 dark:text-amber-400">{{ t('orangeIQTest.groups.limit') }}</p>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AdminGroup } from '@/types'

const MAX_GROUPS = 50
const props = defineProps<{ groups: AdminGroup[]; selected: AdminGroup[]; loading: boolean; error: string }>()
const emit = defineEmits<{
  (event: 'update:selected', ids: number[]): void
  (event: 'reload'): void
}>()
const { t } = useI18n()
const search = ref('')
const platform = ref('')
const selectedIds = computed(() => new Set(props.selected.map((group) => group.id)))
const platforms = computed(() => [...new Set(props.groups.map((group) => group.platform).filter(Boolean))].sort())
const filtered = computed(() => {
  const query = search.value.trim().toLowerCase()
  return props.groups.filter((group) => (!platform.value || group.platform === platform.value) && (!query || `${group.name} ${group.id}`.toLowerCase().includes(query)))
})
const allVisibleSelected = computed(() => filtered.value.length > 0 && filtered.value.every((group) => selectedIds.value.has(group.id)))

function modelCount(group: AdminGroup): number {
  return new Set((group.model_pricing || []).flatMap((entry) => entry.models || [])).size
}
function toggle(group: AdminGroup): void {
  const next = new Set(selectedIds.value)
  if (next.has(group.id)) next.delete(group.id)
  else if (next.size < MAX_GROUPS) next.add(group.id)
  emit('update:selected', [...next])
}
function toggleVisible(): void {
  const next = new Set(selectedIds.value)
  if (allVisibleSelected.value) filtered.value.forEach((group) => next.delete(group.id))
  else filtered.value.forEach((group) => { if (next.size < MAX_GROUPS) next.add(group.id) })
  emit('update:selected', [...next])
}
</script>
