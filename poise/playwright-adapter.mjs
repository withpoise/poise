// Compatibility with Stele's Playwright runner. The consuming project supplies
// the executable, browsers, configuration, fixtures and environment lifecycle.
import fs from 'node:fs';
import {fileURLToPath} from 'node:url';
import {spawnSync} from 'node:child_process';
import {dirname,isAbsolute,join,relative,resolve} from 'node:path';
import {failureValues} from './assertion-values.mjs';

function localVideo(root,result){
  const files=(result?.attachments??[]).filter(a=>a.name==='video' && a.contentType==='video/webm');
  if(files.length!==1 || typeof files[0].path!=='string')return;
  try{
    const path=fs.realpathSync(resolve(root,files[0].path));
    if(!relative(root,path).startsWith('../') && path.endsWith('.webm') && fs.statSync(path).isFile())return path;
  }catch{ /* Recordings are optional. */ }
}

// The normal JSON report remains authoritative for the journey. Join its
// exact attempt to the companion report before attributing any observations.
function observe(root,journey,spec,execution,result,project,attempts) {
  const valid=result?.retry===0 && execution.expectedStatus==='passed' &&
    ((result.status==='passed' && execution.status==='expected')||
     (result.status==='failed' && execution.status==='unexpected'));
  const hits=valid && typeof spec.id==='string' && typeof result.startTime==='string'
    ?attempts.filter(a=>a.id===spec.id && a.name===journey.test.name && a.project===project &&
      a.file===resolve(root,journey.test.path) && a.retry===0 && a.start===result.startTime &&
      a.status===result.status):[];
  const events=hits.length===1 && Array.isArray(hits[0].events)?hits[0].events:[];
  return journey.outcomes.map(({id,line,column,site,review,occurrences,locations})=>{
    if(review)return {id,status:'review',reason:review};
    // Repeating one call cannot compensate for a different call that never ran.
    const groups=(locations??[{line,column,site}]).map(loc=>events.filter(e=>
      e.line===loc.line && e.column===loc.column && e.site===loc.site));
    const matches=groups.flat();
    const complete=locations?groups.every(group=>group.length===1):matches.length===occurrences;
    const status=matches.some(e=>e.status==='failed')?'failed':
      complete && matches.every(e=>e.status==='passed')?'passed':'incomplete';
    return {id,status,observed:matches.length,...failureValues(matches)};
  });
}

function attachedCoverage(result){
  if(result?.retry!==0)return;
  const hits=(result.attachments??[]).filter(a=>a.name==='poise-coverage');
  if(!hits.length)return;
  const [hit]=hits;
  if(hits.length!==1||hit.contentType!=='application/json'||typeof hit.body!=='string')
    throw Error('Expected one inline poise-coverage JSON attachment');
  const payload=JSON.parse(Buffer.from(hit.body,'base64').toString('utf8'));
  if(!Array.isArray(payload?.files))throw Error('Invalid poise-coverage attachment');
  return {files:payload.files};
}

export function readBatch(root,batch,project,report,status,attempts=[],coverage=false){
  if(!isAbsolute(report.config.rootDir) || !Array.isArray(report.errors) || report.errors.length)
    throw Error('Browser setup or reporting failed');
  // Top-level tests only. A title in a nested describe cannot satisfy a selector.
  const specs=report.suites.flatMap(s=>s.specs);
  const rows=batch.map(journey=>{
    const {key,test}=journey;
    const hits=specs.filter(s=>s.title===test.name && resolve(report.config.rootDir,s.file)===resolve(root,test.path));
    const tests=hits.length===1 ? hits[0].tests : [];
    const execution=tests.length===1 && tests[0].projectName===project ? tests[0] : null;
    const result=execution?.results.length===1 ? execution.results[0] : null;
    const passed=result?.retry===0 && result.status==='passed' && execution.expectedStatus==='passed' && execution.status==='expected';
    const detail=passed?'passed':result?.status==='failed'?'Browser journey failed':
      'Expected one successful '+project+' execution without skips or retries';
    const outcomes=journey.outcomes?observe(root,journey,hits[0],execution,result,project,attempts):undefined;
    const observed=coverage&&attachedCoverage(result);
    return {key,name:test.name,passed,detail,clip:localVideo(root,result),...(outcomes?{outcomes}:{}),
      ...(observed?{coverage:observed}:{})};
  });
  // Keep the other journeys' verdicts on an ordinary assertion failure.
  // A nonzero exit without an attributable failure cannot be called a pass.
  if(status!==0 && (status!==1 || rows.every(row=>row.passed)))throw Error('Adapter failed outside the selected tests');
  return rows;
}

// The reporter normally sees only the matcher location. Mark shared calls
// in memory so two invocations can never borrow each other's observations.
function callSites(batch,file,dir){
  const sites={};
  for(const journey of batch)for(const o of journey.outcomes??[]){
    if(o.site)sites[o.site]=o.testBinding;
  }
  if(!Object.keys(sites).length || process.env.PW_TEST_SOURCE_TRANSFORM)return {};
  const plugin=join(dir,'playwright-sites.cjs');
  fs.copyFileSync(new URL('./playwright-sites.cjs',import.meta.url),plugin);
  fs.writeFileSync(join(dir,'sites.json'),JSON.stringify({file,sites}),{flag:'wx',mode:0o600});
  return {PW_TEST_SOURCE_TRANSFORM:plugin,PW_TEST_SOURCE_TRANSFORM_SCOPE:file};
}

export function runBrowser(root,journeys,adapter,tmp){
  const rows=[];
  for(const [file,batch] of Object.entries(Object.groupBy(journeys,j=>j.test.path))){
    const titles=[...new Set(batch.map(j=>j.test.name))];
    const output=join(fs.mkdtempSync(join(tmp,'browser-')),'report.json');
    let detail='Missing adapters.playwright in .poise/config.json';
    if(adapter){
      const [program,...args]=adapter.command;
      const collect=batch.some(j=>j.outcomes?.length);
      const companion=fileURLToPath(new URL('./playwright-reporter.mjs',import.meta.url));
      if(collect&&companion.includes(','))throw Error('Playwright reporter paths cannot contain commas.');
      const reporter=collect?'--reporter=json,'+companion:'--reporter=json';
      const observations=output+'.outcomes';
      const pattern='(?:^| )(?:'+titles.map(t=>RegExp.escape(t)).join('|')+')$';
      const transform=callSites(batch,resolve(root,file),dirname(output));
      const proc=spawnSync(program,[...args,'^'+RegExp.escape(resolve(root,file))+'$','--grep',pattern,reporter],{
        cwd:root,stdio:'ignore',timeout:(adapter.timeoutSeconds??2100)*1000,
        env:{...process.env,...transform,NODE_TEST_CONTEXT:undefined,STELE_TEST_FILE:file,
          POISE_PLAYWRIGHT_OUTPUT:collect?observations:undefined,STELE_TEST_NAMES:JSON.stringify(titles),PLAYWRIGHT_JSON_OUTPUT_FILE:output}
      });
      if(proc.error || proc.signal)detail='Could not run browser adapter ('+(proc.error?.code??proc.signal)+')';
      else if(!fs.existsSync(output))detail='No fresh browser report. Check the adapter configuration and artifacts.';
      else{
        let report;
        try{
          report=JSON.parse(fs.readFileSync(output,'utf8'));
          const attempts=collect&&fs.existsSync(observations)?JSON.parse(fs.readFileSync(observations,'utf8')):[];
          rows.push(...readBatch(root,batch,adapter.project,report,proc.status,attempts,adapter.coverage));
          continue;
        }catch(error){detail=report && error.constructor===Error?error.message:'Invalid browser report';}
      }
    }
    for(const {key,test,outcomes} of batch)rows.push({key,name:test.name,passed:false,detail,
      ...(outcomes?{outcomes:outcomes.map(o=>({id:o.id,status:o.review?'review':'incomplete'}))}:{})});
  }
  return rows;
}
