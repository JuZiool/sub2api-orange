export default {
  orangeIQTest: {
    navLabel: '智商测试',
    title: '智商测试',
    description: '为每个所选分组发送一次测试请求，由网关调度器选择实际账号，并保留回答与判题依据。单次结果不代表分组长期能力。',
    tabs: { groups: '1. 分组选择', question: '2. 提示词与答案', results: '3. 最终结果' },
    actions: { refresh: '刷新', clear: '清空选择', previous: '上一步', next: '下一步', start: '开始测试', stop: '停止本轮', retry: '复测', copy: '复制回答', export: '导出 JSON', allResults: '全部结果' },
    groups: {
      title: '选择分组', description: '仅显示 OpenAI、Anthropic 和组合分组。每个分组发送一次请求，实际账号由该分组的网关调度器选择。', selected: '已选 {count} / 50', search: '搜索分组名称或 ID', platform: '平台', allPlatforms: '全部平台', name: '分组', models: '模型数', accounts: '活动账号', empty: '没有符合筛选条件的活动分组', loading: '正在读取分组…', selectVisible: '选择当前结果', clearVisible: '取消当前结果', limit: '一轮最多选择 50 个分组。', selectionChanged: '部分已选分组已停用或删除，已从本轮选择中移除。', requestNote: '测试按分组独立调度；模型必须能被对应分组路由。'
    },
    question: {
      title: '测试题目', preset: '题目模板', candy: '糖果题', custom: '自定义题目', prompt: '提示词', expected: '标准答案', mode: '判题模式', integer: '整数比较', text: '精确文本比较', append: '追加“只输出最终答案，不要解释。”', actualPrompt: '实际发送内容', model: '模型', modelPlaceholder: '选择分组模型候选或手动输入模型 ID', effort: '推理强度', effortDefault: '不指定', unverified: '手动输入，未验证', modelSource: '候选来自所选分组的模型定价配置；上游是否支持该模型与推理档位由本次调度请求确认。', concurrency: '并发请求', groupsCount: '本轮将向 {count} 个分组分别发送一次请求。', noGroup: '请先选择至少一个分组。', noModel: '请选择或输入模型 ID。', noPrompt: '请填写提示词。', noAnswer: '请填写标准答案。', promptTooLong: '提示词（含附加指令）不能超过 8192 个字符。', dirtyPreset: '切换模板会替换当前提示词与答案，继续吗？'
    },
    results: {
      title: '测试结果', progress: '已完成 {done} / {total}', correct: '本次通过 {count}', incorrect: '本次未通过 {count}', unknown: '无法判断 {count}', canceled: '已取消 {count}', group: '所选分组', account: '实际命中账号', model: '请求模型 / 实际发送模型', reportedModel: '上游回报模型', attemptCount: '上游请求次数', status: '状态', verdict: '判定', answer: '提取答案 / 标准答案', elapsed: '耗时', response: '原始回答', queued: '排队中', running: '测试中', completed: '完成', failed: '失败', cancelled: '已取消', correctVerdict: '本次答对', incorrectVerdict: '本次未答对', unknownVerdict: '无法判断', noAnswer: '无文本回答', empty: '开始测试后会在此逐条显示结果。', copied: '回答已复制', copiedFailed: '复制失败', filter: '按判定筛选', showRaw: '展开回答'
    },
    errors: { canceled: '本次请求已取消。', requestFailed: '请求失败。' }
  }
}
