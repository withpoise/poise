import fs from 'node:fs';
import {spawnSync} from 'node:child_process';
import {resolve,relative} from 'node:path';
import {fileURLToPath} from 'node:url';
import {Ajv} from './deps.mjs';
import resultSchema from './schema/adapter-result.schema.json' with {type:'json'};
import {folder,localCache} from './cache.mjs';
import {failureValues} from './assertion-values.mjs';

const host=fileURLToPath(new URL('./extension-host.mjs',import.meta.url));
const validator=new Ajv().compile(resultSchema);

function recording(root,file){
  const path=fs.realpathSync(resolve(root,file));
  if(!/\.(webm|mov|mp4)$/i.test(path)||relative(root,path).startsWith('../')||!fs.statSync(path).isFile())
    throw Error('Expected a local project recording.');
  return path;
}

export function runExtension(root,journey,adapter){
  const {key,test}=journey;
  const expected=journey.outcomes??[];
  const row={key,name:test.name,passed:false};
  const incomplete=expected.map(({id})=>({id,status:'incomplete',observed:0}));
  if(expected.length)row.outcomes=incomplete;
  try {
    localCache(root);
    const dir=fs.mkdtempSync(folder(root,'.poise/.local/runs',true)+'/run-');
    const assertions=expected.filter(o=>o.fingerprint);
    const request={version:1,test,options:adapter.options??{},artifacts:dir,
      ...(assertions.length?{assertions}:{}),
      ...(adapter.coverage?{coverage:adapter.coverage}:{})};
    const p=spawnSync(process.execPath,[host,resolve(root,adapter.module)],{
      cwd:root,env:{...process.env,NODE_TEST_CONTEXT:undefined},encoding:'utf8',
      stdio:['pipe','ignore','pipe','pipe'],input:JSON.stringify(request),timeout:(adapter.timeoutSeconds??600)*1000,
      killSignal:'SIGKILL',maxBuffer:1024*1024
    });
    if(p.error)throw Error(p.error.code==='ETIMEDOUT'?'Adapter timed out':p.error.message);
    if(p.status!==0)throw Error(p.stderr?.trim().slice(-500)||'Adapter exited without a result');
    let result;
    try{result=JSON.parse(p.output[3]);}catch{throw Error('Adapter returned no valid JSON result');}
    if(!validator(result))throw Error('Invalid adapter result: '+validator.errors[0].message);
    if(result.recording!==undefined)row.clip=recording(root,result.recording);
    if(adapter.coverage&&result.coverage)row.coverage=result.coverage;
    const events=result.observations??[];
    if(expected.length)row.outcomes=expected.map(({id,observation,fingerprint,occurrences})=>{
      const hits=events.filter(e=>e.name===(fingerprint??observation));
      const status=hits.some(e=>e.status==='failed')?'failed':hits.length===occurrences?'passed':'incomplete';
      return {id,status,observed:hits.length,...failureValues(hits)};
    });
    row.passed=result.status==='passed' && events.every(e=>e.status==='passed');
    row.detail=result.detail?.slice(0,2000) || (row.passed?'passed':'Journey failed');
  }catch(e){row.detail=test.runner+' · '+e.message;}
  return row;
}
