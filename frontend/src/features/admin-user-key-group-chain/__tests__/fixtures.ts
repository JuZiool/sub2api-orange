import type { Group } from '@/types'
import type { AdminChainMode, OrangeAdminApiKey } from '../types'

export const group = (id: number) => ({ id, name: `Group ${id}`, platform: 'openai', subscription_type: 'standard', rate_multiplier: 1 }) as Group
export function key(id = 7, mode: AdminChainMode = 'aggregate', ids = [1, 2]): OrangeAdminApiKey {
  return {
    id, user_id: 77, name: `Key ${id}`, key: 'sk-test-key', group_id: ids[0] ?? null,
    orange_group_chain: {
      api_key_id: id, primary_group_id: ids[0] ?? null, mode, revision: `revision-${id}`,
      constraints: { max_group_count: 9 },
      members: ids.map((id, index) => ({ group_id: id, priority: index + 1, group: group(id), state: 'available' }))
    },
    orange_group_context: {
      items: [1, 2, 3].map((id) => ({ group: group(id), can_bind: true, auto_grant: false })),
      user_group_rates: { 1: 0.5 }
    }
  } as OrangeAdminApiKey
}
export function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (error: Error) => void
  const promise = new Promise<T>((res, rej) => { resolve = res; reject = rej })
  return { promise, resolve, reject }
}
