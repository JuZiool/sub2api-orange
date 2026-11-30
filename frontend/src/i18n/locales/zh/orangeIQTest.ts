export default {
  orangeIQTest: {
    navLabel: '智商测试',
    title: '智商测试',
    description: '按所选账号逐个发送同一道文本题，并保留本次回答与判题依据。单次结果不代表账号的长期能力。',
    tabs: { accounts: '1. 账号选择', question: '2. 提示词与答案', results: '3. 最终结果' },
    actions: { refresh: '刷新', clear: '清空选择', previous: '上一步', next: '下一步', start: '开始测试', stop: '停止本轮', retry: '复测', copy: '复制回答', export: '导出 JSON', remove: '移除', selectPage: '选择本页', clearPage: '取消本页', allResults: '全部结果' },
    account: {
      title: '选择账号', description: '仅可测试启用的 OpenAI 与 Anthropic OAuth/API Key 文本账号。每个账号单独请求，不会通过分组调度替换目标。',
      search: '按账号名称搜索', platform: '平台', allPlatforms: '全部平台', type: '账号类型', allTypes: '全部类型', groupFilter: '分组 ID', status: '状态', active: '启用', selected: '已选 {count} / 50',
      name: '账号', id: 'ID', groups: '分组', empty: '当前筛选没有账号', loading: '正在读取账号…', loadError: '账号列表读取失败。', page: '第 {page} / {pages} 页', previous: '上一页', next: '下一页', samePlatform: '一批测试仅支持同一平台，请另建一批。', limit: '一批最多选择 50 个账号。', noSelectable: '此账号状态或类型不支持测试。', expired: '已过期'
    },
    question: {
      title: '测试题目', preset: '题目模板', candy: '糖果题', custom: '自定义题目', prompt: '提示词', expected: '标准答案', mode: '判题模式', integer: '整数比较', text: '精确文本比较', append: '追加“只输出最终答案，不要解释。”', actualPrompt: '实际发送内容', model: '模型', modelPlaceholder: '选择候选模型或手动输入模型 ID', effort: '推理强度', effortDefault: '不指定', unverified: '手动输入，未验证', modelSource: '模型候选来自本地目录/账号映射；推理档位按服务端支持规则生成，具体账号的上游兼容性需由本次请求确认。', concurrency: '并发请求', accountsCount: '本轮将向 {count} 个账号分别发送一次请求。', loadingModels: '正在读取所选账号的模型候选…', loadModelsError: '模型候选读取失败，可手动输入模型 ID。', noCommonModels: '所选账号没有共同候选模型，请手动输入一个模型 ID。', noAccount: '请先选择一个账号。', noModel: '请选择或输入模型 ID。', noPrompt: '请填写提示词。', noAnswer: '请填写标准答案。', promptTooLong: '提示词（含附加指令）不能超过 8192 个字符。', dirtyPreset: '切换模板会替换当前提示词与答案，继续吗？', candyPrompt: '在一个黑色的袋子里放有三种口味的糖果，每种糖果有两种不同的形状（圆形和五角星形，不同的形状靠手感可以分辨）。现已知不同口味的糖和不同形状的数量统计如下表。参赛者需要在活动前决定摸出的糖果数目，那么，最少取出多少个糖果才能保证手中同时拥有不同形状的苹果味和桃子味的糖？（同时手中有圆形苹果味匹配五角星桃子味糖果，或者有圆形桃子味匹配五角星苹果味糖果都满足要求）\n\n| 形状 | 苹果味 | 桃子味 | 西瓜味 |\n| --- | ---: | ---: | ---: |\n| 圆形 | 7 | 9 | 8 |\n| 五角星形 | 7 | 6 | 4', candyAnswer: '21'
    },
    results: {
      title: '测试结果', progress: '已完成 {done} / {total}', correct: '本次通过 {count}', incorrect: '本次未通过 {count}', unknown: '无法判断 {count}', canceled: '已取消 {count}', account: '账号', model: '请求模型 / 实际发送模型', reportedModel: '上游回报模型', attemptCount: '上游请求次数', effort: '推理强度（请求 / 实际发送）', status: '状态', verdict: '判定', answer: '提取答案 / 标准答案', elapsed: '耗时', response: '原始回答', reason: '判题依据', error: '执行信息', queued: '排队中', running: '测试中', completed: '完成', failed: '失败', cancelled: '已取消', correctVerdict: '本次答对', incorrectVerdict: '本次未答对', unknownVerdict: '无法判断', noAnswer: '无文本回答', empty: '开始测试后会在此逐条显示结果。', copied: '回答已复制', copiedFailed: '复制失败', judgingNote: '截断回答若出现标准整数即判为答对；未命中时按完整性和明确答案规则判定。', filter: '按判定筛选', showRaw: '展开回答', hideRaw: '收起回答'
    },
    errors: { unknown: '无法判定', canceled: '本次请求已取消。' }
  }
}
