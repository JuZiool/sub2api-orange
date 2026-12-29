import type { Account } from '@/types'

// Orange 特有：只为提示词分流识别模型别名。请求仍提交公开名，由后端完成实际路由。
export function resolveOpenAITestPromptModel(account: Account | null, model: string): string {
  if (account?.platform !== 'openai') return model
  const id = model.trim()
  if (!id) return id

  // 与账号测试服务一致，透传筛选只使用映射键，不改变请求模型。
  const extra = account.extra
  const passthrough = typeof extra?.openai_passthrough === 'boolean'
    ? extra.openai_passthrough
    : extra?.openai_oauth_passthrough === true
  if (passthrough) return id

  const mapping = account.credentials?.model_mapping
  if (!mapping || typeof mapping !== 'object' || Array.isArray(mapping)) return id

  // 对齐 Account.GetMappedModel，精确键优先，其次选择末尾 * 前缀最长的规则。
  let longest = 0
  let target = id
  for (const [key, value] of Object.entries(mapping)) {
    if (typeof value !== 'string') continue
    if (key === id) return value.trim() || id
    if (key.length > longest && key.endsWith('*') && id.startsWith(key.slice(0, -1))) {
      longest = key.length
      target = value.trim() || id
    }
  }
  return target
}
