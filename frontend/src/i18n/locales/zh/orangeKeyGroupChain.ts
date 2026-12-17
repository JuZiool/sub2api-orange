/** Orange 特有：API 密钥聚合分组行内选择器文案。 */
export default {
  orangeKeyGroupChain: {
    fallbackGroupHint: '优先尝试主分组。模型不支持、没有可用账号或可重试的上游故障耗尽换号次数时，可切换到兜底分组。计费、订阅和组级限流按实际使用的分组执行。',
    fallbackGroupInvalid: '兜底分组必须与主分组不同，且平台和订阅类型相同',
    aggregateModeHint: '按优先级尝试同平台、同订阅类型的可用分组。计费、订阅和组级限流跟随实际使用的分组。',
    aggregateGroupChainHint: '每次请求从优先级 1 开始。请选择平台和订阅类型相同的分组。',
    selectPriorityGroup: '选择第 {priority} 优先级分组',
    adjustPriority: '调整 {name} 的分组优先级，当前为第 {priority} 优先级',
    priorityHint: '点击调整分组优先级，1 最先尝试；选择后自动保存',
    priorityChangedSuccess: '分组优先级已更新',
    groupChangedSuccess: '聚合分组更新成功',
    invalidChain: '聚合分组链状态已变化，请刷新列表后重试',
    noReplacementGroups: '没有可替换的同类型分组'
  }
}
