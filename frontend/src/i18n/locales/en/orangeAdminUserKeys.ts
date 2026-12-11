export default {
  orangeAdminUserKeys: {
    loadFailed: 'Failed to load key group configuration. Please retry.', retry: 'Retry',
    edit: 'Edit group configuration', editHint: 'Configure groups in order. The first is the primary group. All changes are saved together.',
    mode: 'Key group mode', normal: 'Standard key', fallback: 'Fallback', aggregate: 'Aggregated key',
    primary: 'Primary', member: 'Group at priority {priority}', unavailable: 'Unavailable',
    autoGrant: 'Primary group access granted automatically', remove: 'Remove', add: 'Add group', bind: 'Bind primary group',
    unbind: 'Unbind primary group and clear configuration', removals: 'Saving will remove: {names}',
    saved: 'Key group configuration updated', saveFailed: 'Failed to save group configuration', chooseFallback: 'Select fallback group',
    saving: 'This key is being saved. Please wait.', fallbackCleared: 'The former fallback is now primary. The fallback configuration was cleared.',
    states: {
      available: 'Available', missing: 'Group not found', disabled: 'Group disabled or unavailable',
      no_permission: 'User lacks group access or an active subscription', scope_mismatch: 'Platform or subscription type differs from primary group'
    }
  }
}
