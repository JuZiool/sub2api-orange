import { apiClient } from '@/api/client'

export interface LuckyPacket {
  id?: number
  code: string
  total_cents: number
  shares: number
  remaining: number
  expires_at: string
}

const path = '/admin/orange/lucky-packets'

export async function recentPackets() {
  return (await apiClient.get<LuckyPacket[]>(path)).data
}

export async function createPacket(totalCents: number, shares: number, key: string) {
  const { data } = await apiClient.post<LuckyPacket>(
    path, { total_cents: totalCents, shares },
    { headers: { 'Idempotency-Key': key } }
  )
  return data
}

export interface PacketSettings {
  enabled: boolean
  max_cents: number
  daily_cents: number
  max_shares: number
}
export interface PacketLimits extends PacketSettings {
  available_cents: number
  has_history: boolean
}
export interface PacketRecord {
  id: number
  source: 'user' | 'admin'
  email?: string
  total_cents: number
  shares: number
  used: number
  claimed_cents: number
  refunded_cents: number
  created_at: string
  expires_at: string
  refunded_at?: string
  state: 'open' | 'empty' | 'pending' | 'returned' | 'expired'
  code?: string
  claims?: { email: string; claimed_at: string; cents: number }[]
}

const personal = '/orange/lucky-packets'
const records = path + '/records'
export const packetApi = {
  settings: async () => (await apiClient.get<PacketSettings>(path + '/settings')).data,
  save: async (config: PacketSettings) => (await apiClient.put<PacketSettings>(path + '/settings', config)).data,
  limits: async () => (await apiClient.get<PacketLimits>(personal + '/limits')).data,
  send: async (total_cents: number, shares: number, key: string) =>
    (await apiClient.post<{ id: number }>(personal, { total_cents, shares }, { headers: { 'Idempotency-Key': key } })).data,
  list: async (admin: boolean, params: Record<string, string | number>) =>
    (await apiClient.get<{ items: PacketRecord[]; more: boolean }>(admin ? records : personal, { params })).data,
  detail: async (admin: boolean, id: number) =>
    (await apiClient.get<PacketRecord>((admin ? records : personal) + '/' + id)).data,
  adminCode: async (id: number) =>
    (await apiClient.get<{ code: string }>(records + '/' + id + '/code')).data.code
}
