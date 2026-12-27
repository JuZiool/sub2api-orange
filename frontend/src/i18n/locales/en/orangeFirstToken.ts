export default {
  orangeFirstToken: {
    saved: 'Body savings', encodingTime: 'Encoding (in preparation)', skip: 'Skipped encoding',
    reasons: { off: 'Disabled', paused: 'Paused', stale: 'Review settings', ineligible: 'Ineligible', size: 'Out of size range', busy: 'Busy', savings: 'Savings below 10% (previous policy)', not_smaller: 'Compressed body was not smaller', error: 'Encoding failed' },
    title: 'Time to first token',
    loading: 'Loading details…',
    empty: 'No timing breakdown was captured for this request. Only recorded usage is available.',
    failed: 'Could not load details. Reopen to retry.',
    prepare: 'Preparation',
    retry: 'Preparation and prior attempts',
    connection: 'Acquire connection',
    write: 'Write request',
    headers: 'Wait for headers',
    output: 'Wait for first output',
    unknown: 'Unattributed',
    context: 'Context',
    uncached: 'Uncached input',
    request: 'Body · original → sent',
    encoding: 'Compression · request / response',
    transport: 'Upstream connection',
    active: 'Other in-flight requests',
    switches: 'Account switches',
    identity: 'None',
    other: 'Other',
    reused: 'Reused',
    fresh: 'New',
    note: 'Measured from the start of this forward, excluding prior queue time. In-flight counts cover this account’s OpenAI HTTP requests on this instance.'
  }
}
