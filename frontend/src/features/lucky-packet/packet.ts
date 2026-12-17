// 输入金额以字符串拆分为整数分，避免浮点舍入带来多发或少发。
export function packetCents(input: string): number {
  if (!/^(?:\d+\.?\d{0,2}|\.\d{1,2})$/.test(input)) return 0
  const [whole, fraction = ''] = input.split('.')
  const cents = Number(whole) * 100 + Number(fraction.padEnd(2, '0'))
  return cents <= 100000000 ? cents : 0
}

export interface PacketResult {
  type: string
  value: number
  repeated?: boolean
}

export function successKey(result: PacketResult) {
  if (result.type !== 'orange_packet') return 'redeem.codeRedeemSuccess'
  return result.repeated ? 'orangePacket.repeated' : 'orangePacket.received'
}

export function packetErrorKey(reason?: string) {
  if (reason === 'ORANGE_PACKET_EMPTY') return 'orangePacket.empty'
  if (reason === 'ORANGE_PACKET_EXPIRED') return 'orangePacket.expired'
  if (reason === 'ORANGE_PACKET_SELF') return 'orangePacket.self'
  return 'redeem.failedToRedeem'
}

export function packetType(type: string) {
  return ['orange_packet_send', 'orange_packet_recv', 'orange_packet_return'].includes(type)
}

export function packetMoney(cents: number) {
  return '$' + (cents / 100).toFixed(2)
}

export function packetCreateError(reason?: string) {
  switch (reason) {
    case 'ORANGE_PACKET_DISABLED': return 'orangePacket.closed'
    case 'ORANGE_PACKET_REFUND': return 'orangePacket.refund'
    case 'ORANGE_PACKET_BALANCE': return 'orangePacket.insufficient'
    case 'ORANGE_PACKET_INVALID':
    case 'ORANGE_PACKET_LIMIT': return 'orangePacket.limited'
    default: return 'orangePacket.uncertain'
  }
}
