import {spawnSync} from 'node:child_process';
import fs from 'node:fs';
import {dirname,join,resolve} from 'node:path';
import {tmpdir} from 'node:os';
import {fileURLToPath} from 'node:url';
import {runExtension} from './extensions.mjs';
import {runBrowser} from './playwright-adapter.mjs';

function vitestCli(root){
  const manifest=resolve(root,'node_modules/vitest/package.json');
  if(!fs.existsSync(manifest))throw Error('Vitest is missing. Install the project dependencies and run Poise at the workspace root.');
  const {bin}=JSON.parse(fs.readFileSync(manifest,'utf8'));
  const executable=typeof bin==='string'?bin:bin?.vitest;
  if(!executable)throw Error('The project Vitest package has no CLI.');
  return join(dirname(manifest),executable);
}
function escapePattern(value){
  return value.replace(/[.*+?^${}()|[\]\\]/g,'\\$&');
}

export function runTargets(paths,graph,{selected,capture,progress}) {
  const runs=[], recordings={}, clips={};
  const tmp=fs.mkdtempSync(join(tmpdir(),'poise-test-'));
  try {
    for(const project of paths) {
      // Vitest reports canonical absolute filenames, including /private/var on macOS.
      const root=fs.realpathSync(project);
      const config=JSON.parse(fs.readFileSync(join(root,'.poise/config.json')));
      const prefix=config.repo+'/';
      const checks=[...graph.checks,...graph.journeys].filter(c=>c.key.startsWith(prefix)&&(!selected||selected.has(c.key)));
      const startJourneys=items=>{
        const keys=items.filter(c=>graph.journeys.includes(c)).map(c=>c.key);
        if(keys.length)progress?.({event:'journey.started',keys});
      };
      const vitest=checks.filter(c=>c.test.runner==='vitest');
      const files=[...new Set(vitest.map(c=>resolve(root,c.test.path)))];
      if(files.length) {
        startJourneys(vitest);
        const output=join(tmp,'results-'+runs.length+'.json');
        const cli=vitestCli(root);
        const names=vitest.map(({test})=>escapePattern([...(test.suite??[]),test.name].join(' > ')));
        const evidence=output+'.steps',failures=output+'.failures';
        const reporter=fileURLToPath(new URL('./vitest-detail.mjs',import.meta.url));
        const proc=spawnSync(process.execPath,[cli,'run','--reporter=json','--reporter='+reporter,'--outputFile='+output,
          '--no-cache','--testNamePattern','^(?:'+[...new Set(names)].join('|')+')$',...files],{cwd:root,timeout:30000,encoding:'utf8',
          env:{...process.env,NODE_TEST_CONTEXT:undefined,POISE_FAILURES:failures,POISE_CAPTURE:capture?evidence:undefined}});
        if(proc.error || !fs.existsSync(output)) throw Error('Vitest did not return results. '+(proc.error?.message??proc.stderr.slice(-500)));
        const report=JSON.parse(fs.readFileSync(output,'utf8'));
        const details=fs.existsSync(failures)?fs.readFileSync(failures,'utf8').trim().split('\n').map(s=>JSON.parse(s)):[];
        if(capture && fs.existsSync(evidence)) {
          const recorded=JSON.parse(fs.readFileSync(evidence,'utf8'));
          for(const j of graph.journeys.filter(j=>j.key.startsWith(prefix)&&(!selected||selected.has(j.key)))) {
            const frames=recorded[j.key.slice(prefix.length)];
            if(frames?.length===j.steps.length && frames.every((s,i)=>prefix+s.id===j.steps[i]))
              recordings[j.key]=frames;
          }
        }
        const results=report.testResults.flatMap(file=>file.assertionResults.map(a=>({...a,path:file.name})));
        const start=runs.length;
        for (const {key,test} of vitest) {
          const hits=results.filter(a=>a.path===resolve(root,test.path) && a.title===test.name &&
            JSON.stringify(a.ancestorTitles)===JSON.stringify(test.suite??[]));
          const hit=hits.length===1?hits[0]:null;
          const failure=details.find(d=>d.path===hit?.path && d.name===test.name &&
            JSON.stringify(d.suite)===JSON.stringify(test.suite??[]));
          runs.push({key,name:test.name,passed:hit?.status==='passed',
            detail:hit?(failure?.detail||hit.failureMessages?.[0]?.split('\n')[0]||hit.status):'Expected exactly one execution'});
        }
        if((proc.status!==0 || !report.success) && runs.slice(start).every(r=>r.passed))
          throw Error('Vitest failed outside the linked assertions.');
      }
      for(const journey of checks){
        const adapter=config.adapters?.[journey.test.runner];
        if(adapter?.version!==1)continue;
        startJourneys([journey]);
        const {clip,...row}=runExtension(root,journey,adapter);
        runs.push(row);
        if(clip)clips[row.key]=clip;
      }
      const browser=checks.filter(c=>c.test.runner==='playwright');
      startJourneys(browser);
      for(const {clip,...row} of runBrowser(root,browser,config.adapters?.playwright,tmp)){
        runs.push(row);
        if(clip)clips[row.key]=clip;
      }
      for(const check of checks.filter(c=>c.test.runner==='node')) {
        const {key,test}=check;
        startJourneys([check]);
        const pattern=[...test.suite??[],test.name].join(' ').replace(/[.*+?^${}()|[\]\\]/g,'\\$&');
        const p=spawnSync(process.execPath,['--test','--test-reporter='+new URL('./reporter.mjs',import.meta.url),
          '--test-name-pattern=^'+pattern+'$',resolve(root,test.path)],
          {cwd:root,encoding:'utf8',timeout:30000,env:{...process.env,NODE_TEST_CONTEXT:undefined}});
        if(p.error) throw p.error;
        const hits=p.stdout.trim().split('\n').filter(Boolean).map(s=>JSON.parse(s)).filter(t=>t.name===test.name);
        const passed=p.status===0 && hits.length===1 && hits[0].passed;
        runs.push({key,name:test.name,passed,detail:hits[0]?.error|| (passed?'passed':'Missing, skipped, duplicate or failed test')});
      }
    }
    const remaining=new Set([...graph.journeys,...graph.checks].map(item=>item.key).filter(key=>!selected||selected.has(key)));
    for(const row of runs)if(!remaining.delete(row.key))throw Error('Unexpected or duplicate result '+row.key);
    if(remaining.size)throw Error('Missing execution for '+[...remaining].join(', '));
    if(!runs.length) throw Error('No linked checks available. Run poise link to connect a rule to code and a test.');
    return {runs,clips,recordings};
  } finally { fs.rmSync(tmp,{force:true,recursive:true}); }
}
