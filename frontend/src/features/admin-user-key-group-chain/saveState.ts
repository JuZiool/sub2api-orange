// Orange 特有：旧主分组按钮与完整链编辑共用每密钥保存锁。
import { reactive } from 'vue'
import { updateAdminOrangeKeyChain } from '@/api/orange'
import { i18n } from '@/i18n'
import type { AdminChainUpdate } from './types'

export const savingAdminKeys = reactive(new Set<number>())
export async function saveAdminKeyChain(id: number, input: AdminChainUpdate) {
  if (savingAdminKeys.has(id)) throw new Error(i18n.global.t('orangeAdminUserKeys.saving'))
  savingAdminKeys.add(id)
  try {
    return await updateAdminOrangeKeyChain(id, input)
  } finally {
    savingAdminKeys.delete(id)
  }
}
