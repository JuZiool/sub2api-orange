/** Orange-specific translations for the API-key aggregate-group picker. */
export default {
  orangeKeyGroupChain: {
    fallbackGroupHint: 'The primary group is tried first. Fallback applies to unsupported models, unavailable accounts and exhausted retries for eligible upstream errors. Billing, subscriptions and group rate limits follow the group used.',
    fallbackGroupInvalid: 'Choose a different group with the same platform and subscription type.',
    aggregateModeHint: 'Eligible groups on the same platform and subscription type are tried in priority order. Billing, subscriptions and group rate limits follow the group used.',
    aggregateGroupChainHint: 'Each request starts at priority 1. Choose groups with the same platform and subscription type.',
    selectPriorityGroup: 'Select priority {priority} group',
    adjustPriority: 'Change group priority for {name}, currently priority {priority}',
    priorityHint: 'Change group priority; 1 is tried first. Changes save automatically.',
    priorityChangedSuccess: 'Group priority updated',
    groupChangedSuccess: 'Aggregate group updated',
    invalidChain: 'The aggregate group chain changed. Refresh the list and try again.',
    noReplacementGroups: 'No compatible replacement groups'
  }
}
