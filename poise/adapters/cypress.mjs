// Cypress selects a spec. Only the exact title path in that spec can pass.
import cypress from 'cypress';
import {resolve,join} from 'node:path';

export default async function run({test,artifacts,options}){
  if(/[,*!?{}[\]]/.test(test.path))throw Error('Use a single Cypress spec path without glob characters.');
  const report=await cypress.run({
    spec:test.path,quiet:true,record:false,
    ...(options.browser?{browser:options.browser}:{}),
    config:{video:true,trashAssetsBeforeRuns:false,videosFolder:join(artifacts,'videos'),
      screenshotsFolder:join(artifacts,'screenshots')}
  });
  const spec=report.runs?.[0];
  if(report.runs?.length!==1 || spec.error || spec.spec.absolute!==resolve(test.path))
    throw Error(report.message||spec?.error||'Expected exactly one Cypress spec.');
  const title=[...test.suite??[],test.name];
  const hits=spec.tests.filter(t=>JSON.stringify(t.title)===JSON.stringify(title));
  if(hits.length!==1||hits[0].attempts.length!==1)
    throw Error('Expected one Cypress test without retries. Check --suite and the exact title.');
  const hit=hits[0];
  const passed=hit.state==='passed'&&hit.attempts[0].state==='passed'&&report.totalFailed===0;
  return {status:passed?'passed':'failed',
    detail:passed?'passed':hit.displayError||'Test skipped or Cypress spec failed',
    ...(spec.video?{recording:spec.video}:{})};
}
