import {inspect} from './inspect.mjs';
import {finishCoverage} from './coverage.mjs';

import {runTargets} from './runtime.mjs';

// Compatibility oracle for migration tests. Excluded from the npm package.
export function runChecks(paths,{capture=false,includeGraph=false,progress}={}) {
  return executeTargets(paths,inspect(paths),{capture,includeGraph,progress});
}

export function executeTargets(paths,graph,{selected,capture,includeGraph,progress}) {
    const {runs,clips,recordings}=runTargets(paths,graph,{selected,capture,progress});
    if(JSON.stringify(inspect(paths).snapshots)!==JSON.stringify(graph.snapshots)) throw Error('Inputs changed during verification');
    if(selected)return {runs,clips};
    const review=graph.rules.filter(rule=>rule.review).map(rule=>rule.key);
    const complete=runs.every(r=>!r.outcomes || r.outcomes.every(o=>o.status==='passed'));
    return {runs,passed:complete && !review.length && runs.every(r=>r.passed),...(review.length?{review}:{}),
      snapshots:graph.snapshots,evidenceKey:graph.evidenceKey,evidenceKeys:finishCoverage(graph.evidenceKeys,runs),
      ...(Object.keys(clips).length?{clips}:{}),...(capture?{recordings}:{}),...(includeGraph?{graph}:{})};
}
