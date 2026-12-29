export default {
  oc: {
    title: 'Upstream request compression', hint: 'Configure by endpoint without testing', endpoint: 'Upstream endpoint', mode: 'Compression policy',
    current: 'Current policy', identity: 'Plain', zstd: 'Zstd', gzip: 'Gzip', off: 'Disable compression',
    auto: 'Automatic (prefer Zstd)', inherit: 'System default', refresh: 'Refresh', loading: 'Loading…',
    dirty: 'Save changes to the URL, key or proxy before configuring compression.', stale: 'The upstream has changed. Select and apply a policy again.',
    optionalTest: 'Compatibility test (optional)', blocked: 'An explicitly rejected algorithm must pass a new test before it can be enabled.',
    model: 'Text model', modelHint: 'Enter an available model name', active: 'Enabled',
    cost: 'A short fixed prompt may incur charges. Quick test sends plain JSON, then Zstd and, only on explicit rejection, Gzip. Up to 3 calls.',
    test_auto: 'Quick test', test_gzip: 'Test Gzip', test_zstd: 'Test Zstd', testing: 'Checking request decoding…', stop: 'Stop',
    passed: 'Passed', unknown: 'Inconclusive', rejected: 'Rejected', untested: 'Untested', paused: 'Paused until {time}',
    apply: 'Apply policy', applied: 'Applied. Other instances may take about 15 seconds to sync.', recommend: 'Test passed. Apply the suggested policy to enable it.',
    review: 'Could not verify support. Check the model, endpoint and response status.', failed: 'Action failed. Refresh and check the account, endpoint and model.',
    policyHint: 'Apply without entering a model. Only smaller request bodies are sent compressed. An unsupported encoding may fail the current request. Explicit rejection pauses that algorithm without an extra retry.',
    streamUpload: 'Stream large uploads', streamOff: 'Not enabled', streamGrants: 'Enabled for this endpoint: {codecs}',
    streamDirect: 'Enable streaming without testing', streamDirectEnabled: 'Streaming uploads enabled. No test request was sent.',
    streamDirectHint: 'No model or test request is needed. If the upstream rejects streaming, the current request may fail without a retry. Later uploads will use a fixed length.',
    streamOptional: 'Streaming compatibility test (optional)',
    streamHint: 'Requests of at least 4 MiB are compressed during upload if the first chunk saves enough space. Otherwise, compression finishes before a fixed-length upload.',
    streamCost: 'Send one short test request using the active codec ({codec}). Charges may apply. A successful test enables streaming for this codec and endpoint immediately.',
    streamEnable: 'Verify and enable streaming', streamDisable: 'Disable all streaming uploads for this endpoint',
    streamEnabled: 'Test passed. Streaming uploads are enabled.', streamFailed: 'Streaming test failed. This codec will continue using fixed-length uploads.',
    streamDisabled: 'Fixed-length uploads restored for this endpoint. The compression policy is unchanged.',
    traffic: 'Account request body savings', day: 'Last 24 hours', week: 'Last 7 days', saved: 'Saved', empty: 'No verified samples',
    samples: '{valid} verified · {compressed} compressed · {excluded} excluded',
    scope: 'OpenAI HTTP streams with first-token records across this account. Excludes retries, account switches, incomplete samples, responses and network overhead.'
  }
}
