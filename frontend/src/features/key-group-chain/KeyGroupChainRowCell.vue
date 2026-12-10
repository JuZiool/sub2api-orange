<template>
  <div class="flex flex-col gap-1">
    <!-- Orange 特有：聚合密钥按优先级展示可替换的分组链，不展示兜底。 -->
    <div v-if="isAggregated" class="flex flex-col gap-1" :aria-busy="saving" data-test="aggregate-group-chain-cell">
      <div
        v-for="(entry, index) in sortedGroups"
        :key="`agg-${row.id}-${entry.group_id}`"
        class="flex items-center gap-1.5"
      >
        <AggregateGroupPriorityPicker
          :key-id="row.id"
          :group-id="entry.group_id"
          :group-name="entry.group?.name ?? `#${entry.group_id}`"
          :priority="index + 1"
          :count="sortedGroups.length"
          :disabled="saving"
          @change="changePriority(index, $event)"
        />
        <AggregateGroupPicker
          :row="chainRow"
          :entry="entry"
          :group-index="index"
          :group-ids="sortedGroupIds"
          :group-options="groupOptions"
          :user-group-rates="userGroupRates"
          :disabled="saving"
          @select="replaceGroup(index, $event)"
        />
      </div>
    </div>
    <template v-else>
      <slot />
      <FallbackGroupPicker
        :row="row"
        :group-options="groupOptions"
        :user-group-rates="userGroupRates"
        @refresh="emit('refresh')"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
/**
 * Orange 特有：密钥列表“分组”列的容器。
 *
 * - 聚合密钥：按链上优先级渲染分组徽标（不展示兜底行）；
 * - 普通 Key / 兜底密钥：原样渲染上游的“主分组”单元格（通过默认插槽传入），
 *   并在下方追加 Orange 的兜底分组选择行。
 *
 * 无分组链配置（group_chain_mode 缺省、groups 为空）时，仅渲染上游主分组单元格 +
 * 一行“未设置兜底分组”，不产生任何请求。
 *
 * 用户已无权限的链成员由后端在列表接口 / 链详情接口里剔除（必要时自动提升链首并写回库），
 * 因此这里只按返回的链原样展示，不做任何可用性判定或标注。
 */
import { useI18n } from 'vue-i18n'
import type { ApiKey } from '@/types'
import AggregateGroupPicker from './AggregateGroupPicker.vue'
import AggregateGroupPriorityPicker from './AggregateGroupPriorityPicker.vue'
import FallbackGroupPicker from './FallbackGroupPicker.vue'
import { useAggregateGroupRow } from './useAggregateGroupRow'
import type { GroupOptionView } from './types'

const props = defineProps<{
  row: ApiKey
  groupOptions: GroupOptionView[]
  userGroupRates: Record<number, number>
}>()

const emit = defineEmits<{
  (e: 'refresh'): void
}>()

const { t } = useI18n()
const { chainRow, isAggregated, sortedGroups, sortedGroupIds, saving, changePriority, replaceGroup } =
  useAggregateGroupRow(() => props.row, () => emit('refresh'), t)
</script>
