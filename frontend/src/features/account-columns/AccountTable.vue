<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseTable from '@/components/common/DataTable.vue'
import type { Column } from '@/components/common/types'
import type { AccountListItem } from '@/types'
import { accountColumns } from './columns'
import SchedulingHeader from './SchedulingHeader.vue'

// Orange 特有：页面仍提供原始插槽和所有操作，表格继续负责行键、排序和虚拟滚动。
const props = defineProps<{ columns: Column[]; data: AccountListItem[] }>()
const { t } = useI18n()
const layout = computed(() => accountColumns(props.columns, t))
const groupedSlots = new Set(['cell-name', 'cell-platform_type', 'cell-capacity', 'cell-schedulable', 'cell-priority'])

const table = useTemplateRef('table')
defineExpose({
  virtualizer: computed(() => table.value?.virtualizer),
  sortedData: computed(() => table.value?.sortedData)
})
</script>

<template>
  <BaseTable ref="table" :columns="layout.columns" :data="data">
    <template v-for="name in Object.keys($slots).filter(key => !groupedSlots.has(key))" #[name]="scope">
      <slot :name="name" v-bind="scope" />
    </template>

    <template #cell-name="cell">
      <div class="flex flex-col gap-1 whitespace-normal text-left [overflow-wrap:anywhere] md:max-w-[15rem]">
        <slot name="cell-name" v-bind="cell" />
        <div v-if="layout.platform" class="account-platform max-w-full">
          <slot name="cell-platform_type" v-bind="cell" :value="cell.row.platform_type" />
        </div>
      </div>
    </template>

    <template #header-scheduling="header">
      <SchedulingHeader v-bind="header" />
    </template>
    <template #cell-scheduling="cell">
      <div class="grid grid-cols-[max-content_auto] items-center justify-items-center gap-x-2 gap-y-1 text-left text-xs md:min-w-max md:max-w-44">
        <template v-for="field in layout.scheduling" :key="field.key">
          <span class="justify-self-start text-gray-500 dark:text-dark-400">{{ field.label }}</span>
          <div class="flex items-center" :class="{ capacity: field.key === 'capacity' }">
            <slot :name="`cell-${field.key}`" v-bind="cell" :value="cell.row[field.key]" />
          </div>
        </template>
      </div>
    </template>
  </BaseTable>
</template>

<style scoped>
/* Compact 有空间时贴着平台标签；多行配额徽章各自按内容定宽。 */
.account-platform > :deep(div) {
  flex-flow: row wrap;
  align-items: flex-start;
  column-gap: 0.5rem;
}
.account-platform > :deep(div > div + div) {
  min-height: 1.5rem;
}
.capacity > :deep(div) {
  align-items: flex-start;
}
</style>
