import { computed, defineComponent, h, type PropType, type Ref } from 'vue'
import AccountUsageCell from '@/components/account/AccountUsageCell.vue'
import type { Account, AccountUsageInfo } from '@/types'
import { consolePerformance } from '../config'

type BatchMap<T> = Readonly<Ref<Record<string, T>>>

// 只改变响应式读取的位置，不接管队列、令牌和缓存。每个页面持有自己的映射。
export function createUsageCells(
  usage: BatchMap<AccountUsageInfo | null>,
  errors: BatchMap<string | null>,
  loading: BatchMap<boolean>
) {
  const read = (id: number) => ({
    batchedUsage: usage.value[id] ?? null,
    batchedUsageError: errors.value[id] ?? null,
    batchedUsageLoading: loading.value[id] === true
  })
  if (!consolePerformance.usage) return { UsageCell: AccountUsageCell, batchProps: read }

  // 让读取发生在单元格的渲染作用域内，避免表格插槽订阅整张映射。
  const UsageCell = defineComponent({
    name: 'OrangeUsageCell',
    props: { account: { type: Object as PropType<Account>, required: true } },
    setup(props) {
      const batch = computed<ReturnType<typeof read>>((previous) => {
        const next = read(props.account.id)
        if (previous && previous.batchedUsage === next.batchedUsage &&
          previous.batchedUsageError === next.batchedUsageError &&
          previous.batchedUsageLoading === next.batchedUsageLoading) return previous
        return next
      })
      // 其余属性和事件由 Vue 自动透传给唯一根组件，不增加表格 DOM。
      return () => h(AccountUsageCell, { account: props.account, ...batch.value })
    }
  })
  return { UsageCell, batchProps: () => undefined }
}
