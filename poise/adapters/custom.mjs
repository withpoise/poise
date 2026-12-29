// The working directory is your project root. Import your own runner here.
// Return a verdict only for the exact requested test. Reject missing,
// skipped, duplicate or retried tests. Throw on infrastructure errors.
export default async function run({test, options, artifacts}) {
  // const result = await yourRunner(test.path, test.name, options, artifacts);
  // return {status: result.passed ? 'passed' : 'failed', detail: result.message};
  throw new Error('Implement this adapter for ' + test.path + ' / ' + test.name);
}
