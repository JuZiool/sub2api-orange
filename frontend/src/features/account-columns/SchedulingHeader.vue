<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { Column } from '@/components/common/types'

type Order = 'asc' | 'desc'
const props = defineProps<{
  column: Column
  sortKey: string
  sortOrder: Order
  sort: (key: string, order: Order) => void
}>()
const { t } = useI18n()
const options = computed(() => (props.column.subColumns ?? []).filter(field => field.sortable).flatMap(field =>
  (['asc', 'desc'] as const).map(order => ({
    field, order, value: `${field.key}:${order}`,
    label: t(`orangeAccountColumns.${order}`, { field: field.label })
  }))
))
const current = computed(() => options.value.find(o => o.field.key === props.sortKey && o.order === props.sortOrder))

function changeSort(event: Event) {
  const value = (event.target as HTMLSelectElement).value
  const option = options.value.find(o => o.value === value)
  if (option) props.sort(option.field.key, option.order)
}
</script>

<template>
  <span v-if="!options.length">{{ column.label }}</span>
  <label
    v-else
    class="relative inline-flex h-5 items-center gap-1 whitespace-nowrap rounded hover:text-primary-600 focus-within:ring-2 focus-within:ring-primary-500 dark:hover:text-primary-400"
    :title="current?.label ?? t('orangeAccountColumns.sort')"
  >
    {{ column.label }}
    <span v-if="current" class="inline-flex items-center gap-0.5 text-primary-600 dark:text-primary-400">
      {{ current.field.label }}
      <Icon :name="current.order === 'asc' ? 'arrowUp' : 'arrowDown'" size="xs" />
    </span>
    <Icon v-else name="sort" size="sm" />
    <select
      class="absolute inset-0 h-full w-full cursor-pointer opacity-0"
      :aria-label="t('orangeAccountColumns.sort')"
      :value="current?.value ?? ''"
      @change="changeSort"
    >
      <option value="" disabled>{{ t('orangeAccountColumns.sort') }}</option>
      <option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option>
    </select>
  </label>
</template>
