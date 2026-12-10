<template>
  <div class="relative flex-shrink-0" :title="t('orangeKeyGroupChain.priorityHint')">
    <select
      :value="priority"
      :disabled="disabled"
      :data-test="`aggregate-priority-${keyId}-${groupId}`"
      :aria-label="t('orangeKeyGroupChain.adjustPriority', { name: groupName, priority })"
      class="h-6 w-9 cursor-pointer appearance-none rounded-md border border-primary-100 bg-primary-50 pl-2 pr-3.5 text-xs font-semibold text-primary-700 transition-colors hover:border-primary-300 focus:outline-none focus:ring-2 focus:ring-primary-500/40 disabled:cursor-wait disabled:opacity-50 dark:border-primary-500/20 dark:bg-primary-500/15 dark:text-primary-300"
      @change="changePriority"
    >
      <option v-for="position in count" :key="position" :value="position">{{ position }}</option>
    </select>
    <svg
      class="pointer-events-none absolute right-1 top-1/2 h-2.5 w-2.5 -translate-y-1/2 text-primary-600 dark:text-primary-300"
      viewBox="0 0 12 12"
      fill="none"
      stroke="currentColor"
      stroke-width="1.5"
      aria-hidden="true"
    >
      <path d="m3 4.5 3 3 3-3" stroke-linecap="round" stroke-linejoin="round" />
    </svg>
  </div>
</template>

<script setup lang="ts">
/** Orange 特有：聚合分组的行内目标优先级选择器，1 表示最先尝试。 */
import { useI18n } from 'vue-i18n'

const props = defineProps<{
  keyId: number
  groupId: number
  groupName: string
  priority: number
  count: number
  disabled: boolean
}>()
const emit = defineEmits<{ (e: 'change', priority: number): void }>()
const { t } = useI18n()

function changePriority(event: Event): void {
  const select = event.target as HTMLSelectElement
  const priority = Number(select.value)
  // 服务端保存成功前继续显示原值；失败时无需回滚整条链。
  select.value = String(props.priority)
  if (!props.disabled && priority !== props.priority) emit('change', priority)
}
</script>
