import { apiClient } from '@/api/client'

export interface LuckyPacket {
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
