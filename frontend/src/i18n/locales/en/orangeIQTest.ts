export default {
  orangeIQTest: {
    navLabel: 'IQ Test',
    title: 'IQ Test',
    description: 'Send one test request per selected group. The gateway scheduler picks the actual account, and each result includes the response and judgment evidence. One run does not establish long-term group quality.',
    tabs: { groups: '1. Groups', question: '2. Prompt & answer', results: '3. Results' },
    actions: { refresh: 'Refresh', clear: 'Clear selection', previous: 'Previous', next: 'Next', start: 'Start test', stop: 'Stop run', retry: 'Retest', copy: 'Copy response', export: 'Export JSON', allResults: 'All results' },
    groups: {
      title: 'Select groups', description: 'Only OpenAI, Anthropic, and composite groups are shown. One request is sent for each group; its gateway scheduler selects the actual account.', selected: 'Selected {count} / 50', search: 'Search group name or ID', platform: 'Platform', allPlatforms: 'All platforms', name: 'Group', models: 'Models', accounts: 'Active accounts', empty: 'No active groups match these filters', loading: 'Loading groups…', selectVisible: 'Select visible', clearVisible: 'Clear visible', limit: 'Select up to 50 groups per run.', selectionChanged: 'Inactive or deleted groups were removed from the selection.', requestNote: 'Each request is scheduled independently within its group; the model must be routable there.'
    },
    question: {
      title: 'Test prompt', preset: 'Prompt preset', candy: 'Candy puzzle', custom: 'Custom prompt', prompt: 'Prompt', expected: 'Expected answer', mode: 'Judgment mode', integer: 'Integer comparison', text: 'Exact text comparison', append: 'Append “Output only the final answer. Do not explain.”', actualPrompt: 'Content sent to the model', model: 'Model', modelPlaceholder: 'Choose a group model or enter a model ID', effort: 'Reasoning effort', effortDefault: 'Unspecified', unverified: 'Manual entry, unverified', modelSource: 'Candidates come from the selected groups’ model pricing; upstream model and reasoning support are verified by each scheduled request.', concurrency: 'Concurrent requests', groupsCount: 'This run sends one request to each of {count} groups.', noGroup: 'Select at least one group first.', noModel: 'Choose or enter a model ID.', noPrompt: 'Enter a prompt.', noAnswer: 'Enter the expected answer.', promptTooLong: 'Prompt including the appended instruction must not exceed 8192 characters.', dirtyPreset: 'Switching the preset replaces the prompt and answer. Continue?'
    },
    results: {
      title: 'Results', progress: '{done} / {total} completed', correct: 'Passed this run: {count}', incorrect: 'Not passed this run: {count}', unknown: 'Undetermined: {count}', canceled: 'Canceled: {count}', group: 'Selected group', account: 'Scheduled account', model: 'Requested / sent model', reportedModel: 'Upstream-reported model', attemptCount: 'Upstream requests', status: 'Status', verdict: 'Judgment', answer: 'Extracted / expected answer', elapsed: 'Duration', response: 'Raw response', queued: 'Queued', running: 'Testing', completed: 'Completed', failed: 'Failed', cancelled: 'Canceled', correctVerdict: 'Correct this run', incorrectVerdict: 'Not correct this run', unknownVerdict: 'Undetermined', noAnswer: 'No text response', empty: 'Results appear here after a test starts.', copied: 'Response copied', copiedFailed: 'Copy failed', filter: 'Filter by judgment', showRaw: 'Expand response'
    },
    errors: { canceled: 'This request was canceled.', requestFailed: 'Request failed.' }
  }
}
