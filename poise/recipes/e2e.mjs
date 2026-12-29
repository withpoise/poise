// e2e.com 0.26.1, report-1. Select one target and one exact title path.
import {spawnSync} from 'node:child_process';
import {readFileSync} from 'node:fs';
import {join,relative} from 'node:path';

export default function run({test,options,artifacts}) {
  const {target}=options;
  if(!target||target.includes(',')||test.path.startsWith('-'))throw Error('Use one target and one file.');
  const title=[...test.suite??[],test.name];
  const literal=title.join(' ').replace(/[.*+?^${}()|[\]\\]/g,'\\$&');
  const p=spawnSync('node_modules/.bin/e2e',['run',test.path,'--target',target,
    '--grep','^'+literal+'$','--retries','0','--video','on','--output',relative(process.cwd(),artifacts)],
    {encoding:'utf8',env:{...process.env,E2E_TELEMETRY_DISABLED:'1'}});
  if(p.error)throw p.error;
  const report=JSON.parse(readFileSync(join(artifacts,'report.json'),'utf8'));
  const r=report.run;
  if(report.schemaVersion!=='report-1'||r.errors.length||r.exitCode!==p.status)
    throw Error('Unsupported or incomplete e2e report.');
  const matches=r.results.filter(t=>t.selected);
  const t=matches[0];
  if(matches.length!==1||t.kind!=='test'||t.targetId!==target||t.file!==test.path||
     JSON.stringify(t.titlePath)!==JSON.stringify(title)||t.attempts.length!==1)
    throw Error('Expected one selected test and one attempt.');
  const a=t.attempts[0];
  if(!['passed','failed'].includes(a.status)||a.status!==t.status)
    throw Error('Missing or inconsistent test verdict.');
  const videos=a.artifacts.filter(item=>item.kind==='video');
  const observations=a.steps.filter(s=>s.kind==='assertion'&&s.api?.startsWith('expect.')&&
    s.label&&['passed','failed'].includes(s.status)).map(s=>({name:s.api+' '+s.label,status:s.status}));
  const status=p.status===0&&r.status==='passed'&&a.status==='passed'?'passed':'failed';
  return {status,observations,...(videos.length===1?{recording:join(artifacts,'results',videos[0].path)}:{})};
}
