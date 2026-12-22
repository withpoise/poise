// Compatibility with Stele's Playwright runner. The consuming project supplies
// the executable, browsers, configuration, fixtures and environment lifecycle.
import fs from 'node:fs';
import {spawnSync} from 'node:child_process';
import {isAbsolute,join,relative,resolve} from 'node:path';

function localVideo(root,result){
  const files=(result?.attachments??[]).filter(a=>a.name==='video' && a.contentType==='video/webm');
  if(files.length!==1 || typeof files[0].path!=='string')return;
  try{
    const path=fs.realpathSync(resolve(root,files[0].path));
    if(!relative(root,path).startsWith('../') && path.endsWith('.webm') && fs.statSync(path).isFile())return path;
  }catch{ /* Recordings are optional. */ }
}

export function readBatch(root,batch,project,report,status){
  if(!isAbsolute(report.config.rootDir) || !Array.isArray(report.errors) || report.errors.length)
    throw Error('Browser setup or reporting failed');
  // Top-level tests only. A title in a nested describe cannot satisfy a selector.
  const specs=report.suites.flatMap(s=>s.specs);
  const rows=batch.map(({key,test})=>{
    const hits=specs.filter(s=>s.title===test.name && resolve(report.config.rootDir,s.file)===resolve(root,test.path));
    const tests=hits.length===1 ? hits[0].tests : [];
    const execution=tests.length===1 && tests[0].projectName===project ? tests[0] : null;
    const result=execution?.results.length===1 ? execution.results[0] : null;
    const passed=result?.retry===0 && result.status==='passed' && execution.expectedStatus==='passed' && execution.status==='expected';
    const detail=passed?'passed':result?.status==='failed'?'Browser assertion failed':
      'Expected one successful '+project+' execution without skips or retries';
    return {key,name:test.name,passed,detail,clip:localVideo(root,result)};
  });
  // Keep the other journeys' verdicts on an ordinary assertion failure.
  // A nonzero exit without an attributable failure cannot be called a pass.
  if(status!==0 && (status!==1 || rows.every(row=>row.passed)))throw Error('Adapter failed outside the selected tests');
  return rows;
}

export function runBrowser(root,journeys,adapter,tmp){
  const rows=[];
  for(const [file,batch] of Object.entries(Object.groupBy(journeys,j=>j.test.path))){
    const titles=[...new Set(batch.map(j=>j.test.name))];
    const output=join(fs.mkdtempSync(join(tmp,'browser-')),'report.json');
    let detail='Missing adapters.playwright in .poise/config.json';
    if(adapter){
      const [program,...args]=adapter.command;
      const pattern='(?:^| )(?:'+titles.map(t=>RegExp.escape(t)).join('|')+')$';
      const proc=spawnSync(program,[...args,'^'+RegExp.escape(resolve(root,file))+'$','--grep',pattern,'--reporter=json'],{
        cwd:root,stdio:'ignore',timeout:(adapter.timeoutSeconds??2100)*1000,
        env:{...process.env,NODE_TEST_CONTEXT:undefined,STELE_TEST_FILE:file,
          STELE_TEST_NAMES:JSON.stringify(titles),PLAYWRIGHT_JSON_OUTPUT_FILE:output}
      });
      if(proc.error || proc.signal)detail='Could not run browser adapter ('+(proc.error?.code??proc.signal)+')';
      else if(!fs.existsSync(output))detail='No fresh browser report. Check the adapter configuration and artifacts.';
      else{
        let report;
        try{
          report=JSON.parse(fs.readFileSync(output,'utf8'));
          rows.push(...readBatch(root,batch,adapter.project,report,proc.status));
          continue;
        }catch(error){detail=report && error.constructor===Error?error.message:'Invalid browser report';}
      }
    }
    for(const {key,test} of batch)rows.push({key,name:test.name,passed:false,detail});
  }
  return rows;
}
