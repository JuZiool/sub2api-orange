import type { Account } from '@/types'

// Orange 特有：只为提示词分流识别精确别名。请求仍提交公开名，由后端完成实际路由。
export function resolveOpenAITestPromptModel(account: Account | null, model: string): string {
  if (account?.platform !== 'openai') return model

  // 与账号测试服务一致，透传筛选只使用映射键，不改变请求模型。
  const extra = account.extra
  const passthrough = typeof extra?.openai_passthrough === 'boolean'
    ? extra.openai_passthrough
    : extra?.openai_oauth_passthrough === true
  if (passthrough) return model

  const mapping = account.credentials?.model_mapping
  if (!mapping || typeof mapping !== 'object' || Array.isArray(mapping)) return model
  if (model.includes('*') || !Object.prototype.hasOwnProperty.call(mapping, model)) return model
  const target = (mapping as Record<string, unknown>)[model]
  return typeof target === 'string' && target.trim() ? target.trim() : model
}
