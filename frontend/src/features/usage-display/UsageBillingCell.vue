<!--
  Orange 特有：使用记录「类型」与「计费模式」合并为「计费」列。

  单元格内上下两行徽章：第一行请求类型（可并列原生压缩徽章），第二行计费模式。
  请求类型的文案与配色不在此复制，由上游 `UsageTable.vue` 的
  `getRequestTypeLabel()` / `getRequestTypeBadgeClass()` 通过 props 传入，
  上游新增请求类型时本组件自动跟随；计费模式复用 `utils/billingMode`。
-->
<template>
  <div data-testid="usage-billing-cell" class="flex flex-col items-start gap-1">
    <div class="flex flex-wrap items-center gap-1">
      <span
        data-testid="request-type-badge"
        class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium"
        :class="requestTypeClass"
      >
        {{ requestTypeLabel }}
      </span>
      <span
        v-if="row.native_compaction_v2"
        data-testid="native-compaction-badge"
        class="inline-flex items-center rounded bg-teal-100 px-2 py-0.5 text-xs font-medium text-teal-800 dark:bg-teal-900 dark:text-teal-200"
      >
        {{ t('usage.nativeCompactionV2') }}
      </span>
    </div>
    <span
      data-testid="billing-mode-badge"
      class="inline-flex items-center rounded px-2 py-0.5 text-xs font-medium"
      :class="getBillingModeBadgeClass(billingMode)"
    >
      {{ getBillingModeLabel(billingMode, t) }}
    </span>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AdminUsageLog } from '@/types'
import { getBillingModeBadgeClass, getBillingModeLabel, getDisplayBillingMode } from '@/utils/billingMode'

const props = defineProps<{
  row: AdminUsageLog
  /** 请求类型文案（上游 getRequestTypeLabel 结果） */
  requestTypeLabel: string
  /** 请求类型徽章配色（上游 getRequestTypeBadgeClass 结果） */
  requestTypeClass: string
}>()

const { t } = useI18n()

// 历史图片记录缺 billing_mode 时按 image_count 推导，与上游单元格口径一致
const billingMode = computed(() => getDisplayBillingMode(props.row))
</script>
