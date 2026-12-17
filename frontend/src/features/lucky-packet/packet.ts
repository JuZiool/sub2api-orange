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
  return 'redeem.failedToRedeem'
}
