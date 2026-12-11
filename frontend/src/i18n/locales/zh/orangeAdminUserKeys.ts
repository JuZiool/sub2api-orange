export default {
  orangeAdminUserKeys: {
    loadFailed: '密钥分组配置加载失败，请重试。', retry: '重试',
    edit: '编辑分组配置', editHint: '按顺序配置分组，第一项为主分组。保存后整条配置一起生效。',
    mode: '密钥分组模式', normal: '普通密钥', fallback: '兜底', aggregate: '聚合密钥',
    primary: '主组', member: '优先级 {priority} 的分组', unavailable: '不可用',
    autoGrant: '自动授予主分组权限', remove: '移除', add: '添加分组', bind: '绑定主分组',
    unbind: '解绑主分组并清空整条配置', removals: '保存将移除：{names}',
    saved: '密钥分组配置已更新', saveFailed: '保存分组配置失败', chooseFallback: '选择兜底分组',
    saving: '此密钥正在保存，请稍候', fallbackCleared: '原兜底已改为主分组，兜底配置已清除',
    states: {
      available: '可用', missing: '分组不存在', disabled: '分组已停用或不可用',
      no_permission: '用户无分组权限或有效订阅', scope_mismatch: '与主分组的平台或订阅类型不一致'
    }
  }
}
