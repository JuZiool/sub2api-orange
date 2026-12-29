export default {
  oc: {
    title: '上游请求压缩', hint: '按接口设置，无需先测试', endpoint: '实际出站接口', mode: '压缩策略',
    current: '当前策略', identity: '原文', zstd: 'Zstd', gzip: 'Gzip', off: '禁用请求压缩',
    auto: '自动选择（优先 Zstd）', inherit: '跟随系统', refresh: '刷新', loading: '正在加载…',
    dirty: '上游地址、密钥或代理有改动。请先保存账号，再设置压缩。', stale: '上游信息已变化，请重新选择并应用策略。',
    optionalTest: '兼容性测试（可选）', blocked: '上游已明确拒绝的算法需重新测试通过后才能启用。',
    model: '测试用文本模型', modelHint: '填写该账号可用的模型名', active: '已启用',
    cost: '使用固定短文本，可能产生费用。快速测试先发原文，再测 Zstd，明确拒绝后才测 Gzip，最多 3 次调用。',
    test_auto: '快速测试', test_gzip: '测 Gzip', test_zstd: '测 Zstd', testing: '正在验证上游能否读取请求体…', stop: '停止',
    passed: '通过', unknown: '无法判断', rejected: '明确拒绝', untested: '未测试', paused: '暂停至 {time}',
    apply: '应用策略', applied: '已应用。其他实例可能需要约 15 秒同步。', recommend: '测试通过，已选中推荐策略。点击应用后生效。',
    review: '未验证成功。请检查模型、接口及上游响应状态。', failed: '操作失败。请刷新后检查账号、接口和模型。',
    policyHint: '可直接应用，无需填写模型。仅在请求体变小时发送压缩数据。上游不支持时，当前请求可能失败，系统会暂停被明确拒绝的算法，不额外重发。',
    streamUpload: '大请求流式上传', streamOff: '未启用', streamGrants: '本接口已启用：{codecs}',
    streamDirect: '直接启用流式上传', streamDirectEnabled: '已启用流式上传，未发送测试请求。',
    streamDirectHint: '无需填写模型，不发送测试请求。若上游拒绝流式上传，当前请求可能失败，后续自动恢复定长上传，不额外重发。',
    streamOptional: '流式兼容性测试（可选）',
    streamHint: '请求体至少为 4 MiB，且首段压缩节省的空间足以抵消后续开销时，才会边压缩边上传。否则仍定长发送。',
    streamCost: '使用当前生效的 {codec} 发送 1 次短文本请求，可能产生费用。通过后立即为本接口启用 {codec} 流式上传。',
    streamEnable: '验证并启用流式上传', streamDisable: '停用本接口所有流式上传',
    streamEnabled: '验证通过，已启用流式上传。', streamFailed: '流式验证未通过，当前算法仍使用定长上传。',
    streamDisabled: '本接口已恢复定长上传，压缩策略不变。',
    traffic: '账号请求体节省量', day: '近 24 小时', week: '近 7 天', saved: '节省', empty: '暂无可核验的数据',
    samples: '有效 {valid} 条 · 压缩 {compressed} 条 · 已剔除 {excluded} 条',
    scope: '统计该账号所有接口中有首字明细的 OpenAI HTTP 流式记录。排除重试、换号和信息不完整的样本，不含响应及网络开销。'
  }
}
