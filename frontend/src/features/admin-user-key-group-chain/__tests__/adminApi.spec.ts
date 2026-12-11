import { beforeEach, describe, expect, it, vi } from 'vitest'
import { adminAPI, orangeAdminKeysError, orangeAdminUserRate } from '../adminApi'
import { saveAdminKeyChain, savingAdminKeys } from '../saveState'
import { deferred, key } from './fixtures'
import type { AdminChainResult } from '../types'

const { list, options, update, info } = vi.hoisted(() => ({ list: vi.fn(), options: vi.fn(), update: vi.fn(), info: vi.fn() }))
vi.mock('@/api/admin', () => ({ adminAPI: { users: {}, apiKeys: {}, groups: {} } }))
vi.mock('@/api/orange', () => ({ getAdminOrangeUserKeys: list, getAdminOrangeKeyGroupOptions: options, updateAdminOrangeKeyChain: update }))
vi.mock('@/i18n', () => ({ i18n: { global: { t: (value: string) => value } } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showInfo: info }) }))
beforeEach(() => { vi.clearAllMocks(); savingAdminKeys.clear(); options.mockResolvedValue(key().orange_group_context) })
const page = (ids: number[], pages = 1) => ({ items: ids.map((id) => key(id)), total: ids.length, pages, page: 1, page_size: 100 })

describe('admin key API facade', () => {
  it('loads every page, deduplicates keys, and attaches the target user rates', async () => {
    list.mockResolvedValueOnce(page([1, 2], 2)).mockResolvedValueOnce(page([2, 3]))
    const response = await adminAPI.users.getUserApiKeys(77)
    expect(response.items.map((key) => key.id)).toEqual([1, 2, 3])
    expect(list).toHaveBeenLastCalledWith(77, 2)
    expect(orangeAdminUserRate(response.items[0])).toBe(0.5)
    expect(options).toHaveBeenCalledWith(77)
  })

  it('exposes failures for retry instead of pretending there are no keys', async () => {
    list.mockRejectedValue({ status: 500 })
    await expect(adminAPI.users.getUserApiKeys(78)).rejects.toEqual({ status: 500 })
    expect(orangeAdminKeysError(78)).toBeTruthy()
    list.mockResolvedValue(page([]))
    await adminAPI.users.getUserApiKeys(78)
    expect(orangeAdminKeysError(78)).toBe('')
  })

  it('uses the same per-key save guard for primary and full replacements', async () => {
    const pending = deferred<AdminChainResult>()
    update.mockReturnValue(pending.promise)
    const request = adminAPI.apiKeys.updateApiKeyGroup(7, 2)
    await expect(saveAdminKeyChain(7, { action: 'replace', mode: 'none', group_ids: [1], expected_revision: 'old' })).rejects.toThrow('orangeAdminUserKeys.saving')
    pending.resolve({ api_key: key(), auto_granted_group_access: false, fallback_cleared: true })
    await request
    expect(update).toHaveBeenCalledTimes(1)
    expect(update).toHaveBeenCalledWith(7, { action: 'change_primary', primary_group_id: 2 })
    expect(info).toHaveBeenCalledWith('orangeAdminUserKeys.fallbackCleared')
    expect(savingAdminKeys.size).toBe(0)
  })
})
