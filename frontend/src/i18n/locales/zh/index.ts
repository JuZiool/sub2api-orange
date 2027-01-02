import adminAccessKeys from './adminAccessKeys'
import mcp from './mcp'
import landing from './landing'
import common from './common'
import dashboard from './dashboard'
import channelMonitorV2 from './channelMonitorV2'
import batchImage from './batchImage'
import admin from './admin'
import misc from './misc'
// Orange 特有：Orange 自有命名空间（orangeNav / orangeTokenRanking / orangeSettings / rateCalculator）
import orange from './orange'
import orangePurchaseGuide from './orangePurchaseGuide' // Orange 特有：仅购买引导页及其开关使用。
import orangeLuckyPacket from './orangeLuckyPacket' // Orange 特有：红包专用文案，普通兑换不变。
import orangeFeeCalculator from './orangeFeeCalculator'
// Orange 特有：挂载管理员 IQ 测试独立文案。
import orangeIQTest from './orangeIQTest'
import orangeDowngradeTest from './orangeDowngradeTest'
// Orange 特有：挂载 API 密钥聚合分组行内选择器文案。
import orangeKeyGroupChain from './orangeKeyGroupChain'
import orangeAdminUserKeys from './orangeAdminUserKeys' // Orange 特有：管理员密钥分组配置文案。
import orangeAstra from './orangeAstra' // Orange 特有：仅黑洞入口使用，关闭时不影响原文案。
import orangeChannelCards from './orangeChannelCards' // Orange 特有：渠道状态分组卡片文案。
import orangeFirstToken from './orangeFirstToken' // Orange 特有：仅管理员首字明细使用。
import orangeUpstreamCompression from './orangeUpstreamCompression' // Orange 特有：仅管理员账号压缩面板使用。

export default {
  ...orangeAstra,
  adminAccessKeys,
  mcp,
  ...landing,
  ...common,
  ...dashboard,
  ...channelMonitorV2,
  ...batchImage,
  admin,
  ...misc,
  ...orange,
  orangePurchaseGuide,
  ...orangeLuckyPacket,
  ...orangeFeeCalculator,
  // Orange 特有：合并独立 IQ 测试文案。
  ...orangeIQTest,
  ...orangeDowngradeTest,
  ...orangeKeyGroupChain,
  ...orangeAdminUserKeys,
  ...orangeChannelCards,
  ...orangeFirstToken,
  ...orangeUpstreamCompression,
}
