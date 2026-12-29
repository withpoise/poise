import {execFileSync} from 'node:child_process';
import {verifier} from './install.mjs';
export {digest,verifier} from './install.mjs';
import fs from 'node:fs';
import {resolve,join} from 'node:path';
import {fileURLToPath} from 'node:url';

const here=fileURLToPath(new URL('.',import.meta.url));
const dir=join(here,'.local');
const binary=join(dir,'poise-verifier');
const {version}=JSON.parse(fs.readFileSync(join(here,'package.json')));
const platform=process.platform+'-'+process.arch;
export function buildBridge({target=platform,output=binary}={}){
  const [os,arch]=target.split('-');
  const core=fs.realpathSync(resolve(here,'..'));
  const overlay=join(dir,'poise-overlay-'+target+'.json');
  const goarch=arch==='x64'?'amd64':arch;
  fs.mkdirSync(dir,{recursive:true});
  fs.writeFileSync(overlay,JSON.stringify({Replace:{
    // Poise supplies resolved links. Exclude any annotation adapters staged
    // by a Stele build in this checkout, without modifying Stele itself.
    [join(core,'internal/stele/languages_embedded_'+os+'_'+goarch+'.go')]:join(here,'bridge/languages.go.txt'),
    [join(core,'internal/stele/poise_external.go')]:join(here,'bridge/external.go.txt'),
    [join(core,'cmd/poisebridge/main.go')]:join(here,'bridge/main.go.txt')
  }}));
  execFileSync('go',['build','-tags=','-trimpath','-buildvcs=false','-overlay',overlay,
    '-ldflags=-s -w -X main.version='+version,'-o',output,'./cmd/poisebridge'],{
    cwd:core,env:{...process.env,MISE_GO_VERSION:'1.24.13',CGO_ENABLED:'0',
      GOOS:os,GOARCH:goarch},stdio:'inherit'});
}

// A named outcome is one observation. Project it into one verifier scenario
// per explicitly linked rule without changing the user-facing check totals.
function ruleEvidence(graph,runs){
  const journeys=new Set(graph.journeys.map(j=>j.key));
  const evidence=runs.filter(run=>!journeys.has(run.key));
  const independent=new Set(graph.checks.map(c=>c.key));
  for(const run of evidence)if(!independent.has(run.key))throw Error('Unknown execution '+run.key);
  const checks=graph.checks.slice(), locations={...graph.locations};
  const edges=graph.edges.filter(([,rel])=>!['hasStep','covers','relatesTo'].includes(rel));
  for(const journey of graph.journeys){
    const attempts=runs.filter(run=>run.key===journey.key);
    if(attempts.length>1)throw Error('Duplicate execution '+journey.key);
    for(const outcome of journey.outcomes??[]){
      const observations=attempts[0]?.outcomes?.filter(o=>o.id===outcome.id)??[];
      const hit=observations.length===1?observations[0]:null;
      const passed=hit?.status==='passed' && hit.observed===outcome.occurrences;
      for(const rule of outcome.rules){
        // '/' is outside the ID alphabet. No collision with independent checks.
        const key=[journey.key,outcome.id,rule].join('/');
        checks.push({key,rule});
        locations[key]={path:journey.test.path,// The verifier needs a positive line for file-level links.
          line:outcome.line??locations[journey.key]?.line??1,
          name:journey.test.name+' / '+outcome.id};
        edges.push([key,'verifies',rule]);
        if(!outcome.review && (passed||hit?.status==='failed'))evidence.push({key,passed});
      }
    }
  }
  const covered=new Set(checks.map(check=>check.rule));
  for(const {key} of graph.rules){
    if(!covered.has(key))throw Error('No evidence linked to '+key+'. Link a standalone check or a named journey outcome. A step reference alone does not count.');
  }
  return {graph:{...graph,journeys:[],edges,checks,locations},runs:evidence};
}

export function verifyStele({graph,runs,snapshots},engine=verifier()){
  if(graph.journeys.length)({graph,runs}=ruleEvidence(graph,runs));
  return JSON.parse(execFileSync(engine.path,[],{input:JSON.stringify({graph,runs,snapshots}),
    encoding:'utf8',timeout:10000,maxBuffer:8*1024*1024,stdio:['pipe','pipe','pipe']}));
}
if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url))buildBridge();
