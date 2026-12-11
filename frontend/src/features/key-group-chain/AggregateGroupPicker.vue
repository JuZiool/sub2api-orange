<template>
  <div class="group relative">
    <button
      ref="triggerRef"
      type="button"
      :disabled="disabled"
      :data-test="`aggregate-group-trigger-${row.id}-${entry.priority}`"
      :aria-label="t('orangeKeyGroupChain.selectPriorityGroup', { priority: entry.priority })"
      :title="t('orangeKeyGroupChain.selectPriorityGroup', { priority: entry.priority })"
      @click="togglePicker"
      class="-mx-2 -my-1 flex cursor-pointer items-center gap-2 rounded-lg px-2 py-1 transition-all duration-200 hover:bg-gray-100 disabled:cursor-wait disabled:opacity-50 dark:hover:bg-dark-700"
    >
      <GroupBadge
        v-if="entry.group"
        :name="entry.group.name"
        :platform="entry.group.platform"
        :subscription-type="entry.group.subscription_type"
        :rate-multiplier="entry.group.rate_multiplier"
        :user-rate-multiplier="userGroupRates[entry.group.id]"
        :peak-rate-enabled="entry.group.peak_rate_enabled"
        :peak-start="entry.group.peak_start"
        :peak-end="entry.group.peak_end"
        :peak-rate-multiplier="entry.group.peak_rate_multiplier"
      />
      <span v-else class="text-sm text-gray-500 dark:text-gray-400">#{{ entry.group_id }}</span>
      <span class="text-xs text-gray-500 dark:text-gray-400">{{ t('keys.selectGroup') }}</span>
      <svg
        class="h-3.5 w-3.5 flex-shrink-0 text-gray-400 opacity-60 transition-opacity group-hover:opacity-100"
        fill="none"
        stroke="currentColor"
        viewBox="0 0 24 24"
        stroke-width="2"
        aria-hidden="true"
      >
        <path
          stroke-linecap="round"
          stroke-linejoin="round"
          d="M8.25 15L12 18.75 15.75 15m-7.5-6L12 5.25 15.75 9"
        />
      </svg>
    </button>

    <Teleport to="body">
      <div
        v-if="pickerOpen && pickerPosition && !disabled"
        ref="dropdownRef"
        class="animate-in fade-in slide-in-from-top-2 fixed z-[100000020] w-max max-w-[calc(100vw-16px)] overflow-hidden rounded-xl bg-white shadow-lg ring-1 ring-black/5 duration-200 sm:min-w-[380px] dark:bg-dark-800 dark:ring-white/10"
        style="pointer-events: auto !important"
        :style="{
          top: pickerPosition.top !== undefined ? `${pickerPosition.top}px` : undefined,
          bottom: pickerPosition.bottom !== undefined ? `${pickerPosition.bottom}px` : undefined,
          left: `${pickerPosition.left}px`
        }"
      >
        <div class="border-b border-gray-100 p-2 dark:border-dark-700">
          <div class="relative">
            <svg
              class="absolute left-2.5 top-1/2 h-4 w-4 -translate-y-1/2 text-gray-400"
              fill="none"
              stroke="currentColor"
              viewBox="0 0 24 24"
              stroke-width="2"
              aria-hidden="true"
            >
              <path stroke-linecap="round" stroke-linejoin="round" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z" />
            </svg>
            <input
              v-model="searchQuery"
              type="text"
              class="w-full rounded-lg border border-gray-200 bg-gray-50 py-1.5 pl-8 pr-3 text-sm text-gray-900 placeholder-gray-400 outline-none focus:border-primary-300 focus:ring-1 focus:ring-primary-300 dark:border-dark-600 dark:bg-dark-700 dark:text-white dark:placeholder-gray-500 dark:focus:border-primary-600 dark:focus:ring-primary-600"
              :placeholder="t('keys.searchGroup')"
              @click.stop
            />
          </div>
        </div>
        <div class="max-h-80 overflow-y-auto p-1.5">
          <button
            v-for="option in visibleOptions"
            :key="option.value"
            type="button"
            :data-test="`aggregate-group-option-${row.id}-${entry.priority}-${option.value}`"
            @click="chooseGroup(option.value)"
            :class="[
              'flex w-full items-center justify-between rounded-lg border-b border-gray-100 px-3 py-2.5 text-sm transition-colors last:border-0 dark:border-dark-700',
              isSelected(option.value)
                ? 'bg-primary-50 dark:bg-primary-900/20'
                : 'hover:bg-gray-100 dark:hover:bg-dark-700'
            ]"
            :title="option.description || undefined"
          >
            <GroupOptionItem
              :name="option.label"
              :platform="option.platform"
              :subscription-type="option.subscriptionType"
              :rate-multiplier="option.rate"
              :user-rate-multiplier="option.userRate"
              :peak-rate-enabled="option.peakRateEnabled"
              :peak-start="option.peakStart"
              :peak-end="option.peakEnd"
              :peak-rate-multiplier="option.peakRateMultiplier"
              :description="option.description"
              :selected="isSelected(option.value)"
            />
          </button>
          <div
            v-if="visibleOptions.length === 0"
            class="py-4 text-center text-sm text-gray-400 dark:text-dark-500"
          >
            {{ normalizedQuery ? t('keys.noGroupFound') : t('orangeKeyGroupChain.noReplacementGroups') }}
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
/** Orange 特有：聚合密钥列表内单个优先级分组的替换选择器。 */
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import GroupBadge from '@/components/common/GroupBadge.vue'
import GroupOptionItem from '@/components/common/GroupOptionItem.vue'
import type { ApiKey } from '@/types'
import { aggregateGroupOptionsForPriority } from './chain'
import type { ApiKeyGroupEntry, GroupOptionView } from './types'

const props = defineProps<{
  row: ApiKey
  entry: ApiKeyGroupEntry
  groupIndex: number
  groupIds: number[]
  groupOptions: GroupOptionView[]
  userGroupRates: Record<number, number>
  disabled?: boolean
}>()

const emit = defineEmits<{
  (e: 'select', groupId: number): void
}>()

const { t } = useI18n()
const triggerRef = ref<HTMLButtonElement | null>(null)
const dropdownRef = ref<HTMLElement | null>(null)
const pickerOpen = ref(false)
const searchQuery = ref('')
const pickerPosition = ref<{ top?: number; bottom?: number; left: number } | null>(null)

const candidateOptions = computed(() =>
  aggregateGroupOptionsForPriority(props.groupOptions, props.groupIds, props.groupIndex)
)
const normalizedQuery = computed(() => searchQuery.value.trim().toLowerCase())
const visibleOptions = computed(() => {
  const query = normalizedQuery.value
  if (!query) return candidateOptions.value
  return candidateOptions.value.filter(
    (option) =>
      option.label.toLowerCase().includes(query) ||
      (option.description ? option.description.toLowerCase().includes(query) : false)
  )
})

const isSelected = (groupId: number): boolean => props.groupIds[props.groupIndex] === groupId

const openPicker = () => {
  const el = triggerRef.value
  if (!el) return
  const rect = el.getBoundingClientRect()
  const dropdownEstHeight = 400
  const dropdownEstWidth = Math.min(380, window.innerWidth - 16)
  const spaceBelow = window.innerHeight - rect.bottom
  const spaceAbove = rect.top
  const left = Math.max(8, Math.min(rect.left, window.innerWidth - dropdownEstWidth - 8))
  pickerPosition.value =
    spaceBelow < dropdownEstHeight && spaceAbove > spaceBelow
      ? { bottom: window.innerHeight - rect.top + 4, left }
      : { top: rect.bottom + 4, left }
  searchQuery.value = ''
  pickerOpen.value = true
}

const closePicker = () => {
  pickerOpen.value = false
  pickerPosition.value = null
}

const togglePicker = () => {
  if (props.disabled) return
  if (pickerOpen.value) closePicker()
  else openPicker()
}

const chooseGroup = (groupId: number) => {
  closePicker()
  if (!props.disabled) emit('select', groupId)
}

watch(() => props.disabled, (disabled) => { if (disabled) closePicker() })

const onDocumentClick = (event: MouseEvent) => {
  if (!pickerOpen.value) return
  const target = event.target as Node | null
  if (!target || (!triggerRef.value?.contains(target) && !dropdownRef.value?.contains(target))) {
    closePicker()
  }
}

// Orange 特有：捕获阶段识别外部点击，弹窗内的 click.stop 不阻断其他分组下拉收起。
onMounted(() => document.addEventListener('click', onDocumentClick, true))
onUnmounted(() => document.removeEventListener('click', onDocumentClick, true))
</script>
