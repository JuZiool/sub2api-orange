export default {
  orangeFirstToken: {
    saved: '请求体节省', encodingTime: '压缩耗时（含在准备中）', skip: '跳过压缩',
    reasons: { off: '账号已禁用', paused: '算法已暂停', stale: '配置需复核', ineligible: '请求不适用', size: '体积超出范围', busy: '压缩资源繁忙', savings: '节省不足 10%（旧策略）', not_smaller: '压缩后未变小', error: '本地编码失败' },
    title: '首字耗时明细',
    loading: '正在读取明细…',
    empty: '这条记录没有分段数据。历史记录和未采集的链路仅显示已有用量。',
    failed: '明细加载失败，请重新打开重试。',
    prepare: '转发准备',
    retry: '转发准备及前序尝试',
    connection: '获取连接',
    write: '写入请求',
    headers: '等待响应头',
    output: '等待首个有效输出',
    unknown: '未拆分',
    context: '上下文',
    uncached: '未缓存输入',
    request: '请求体 · 原始 → 发送',
    encoding: '压缩 · 请求 / 响应',
    transport: '上游连接',
    active: '同账号其他在途',
    switches: '换号次数',
    identity: '未压缩',
    other: '其他',
    reused: '复用',
    fresh: '新建',
    note: '按本次转发的首字口径统计，不含转发前排队。在途仅统计本实例的 OpenAI HTTP 请求。'
  }
}
