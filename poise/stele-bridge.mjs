import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import fs from 'node:fs';
import {resolve,join} from 'node:path';
import {fileURLToPath} from 'node:url';

const here=fileURLToPath(new URL('.',import.meta.url));
const dir=join(here,'.local');
const binary=join(dir,'poise-verifier');
const {version}=JSON.parse(fs.readFileSync(join(here,'package.json')));
const platform=process.platform+'-'+process.arch;
const manifestPath=join(here,'native','manifest.json');
export const digest=path=>createHash('sha256').update(fs.readFileSync(path)).digest('hex');

export function buildBridge({target=platform,output=binary}={}){
  const [os,arch]=target.split('-');
  const core=fs.realpathSync(resolve(here,'..'));
  const overlay=join(dir,'poise-overlay-'+target+'.json');
  fs.mkdirSync(dir,{recursive:true});
  fs.writeFileSync(overlay,JSON.stringify({Replace:{
    [join(core,'internal/stele/poise_external.go')]:join(here,'bridge/external.go.txt'),
    [join(core,'cmd/poisebridge/main.go')]:join(here,'bridge/main.go.txt')
  }}));
  execFileSync('go',['build','-tags=','-trimpath','-buildvcs=false','-overlay',overlay,
    '-ldflags=-s -w -X main.version='+version,'-o',output,'./cmd/poisebridge'],{
    cwd:core,env:{...process.env,MISE_GO_VERSION:'1.24.13',CGO_ENABLED:'0',
      GOOS:os,GOARCH:arch==='x64'?'amd64':arch},stdio:'inherit'});
}

export function verifier(){
  let path=binary;
  const bundled=fs.existsSync(manifestPath);
  if(bundled){
    const manifest=JSON.parse(fs.readFileSync(manifestPath,'utf8'));
    if(manifest.version!==version)throw Error('Verifier version mismatch. Reinstall Poise.');
    if(!manifest.targets[platform])throw Error('Unsupported verifier platform '+platform+'. Use macOS or Linux on arm64 or x64.');
    path=join(here,'native',platform);
    if(!fs.existsSync(path)||digest(path)!==manifest.targets[platform])
      throw Error('Missing or damaged Poise verifier for '+platform+'. Reinstall Poise.');
    // npm may strip executable permissions from files outside package.bin.
    if(!(fs.statSync(path).mode & 0o111))fs.chmodSync(path,0o755);
  }else if(!fs.existsSync(join(here,'bridge/main.go.txt'))||!fs.existsSync(binary)){
    throw Error('No matching verifier. Reinstall the complete Poise package or build the development verifier.');
  }
  const actual=execFileSync(path,['--version'],{encoding:'utf8',timeout:5000}).trim();
  if(actual!==version)throw Error('Verifier version mismatch. Expected '+version+', found '+actual+'.');
  return {path,version,platform,bundled};
}
export function verifyStele({graph,runs,snapshots},engine=verifier()){
  // The native verifier consumes rule evidence only. Keep the original digests
  // and all rule edges. Unknown executions must still reach its validation.
  if(graph.journeys.length){
    const journeys=new Set(graph.journeys.map(j=>j.key));
    runs=runs.filter(run=>!journeys.has(run.key));
    graph={...graph,journeys:[],edges:graph.edges.filter(([,rel])=>!['hasStep','covers','relatesTo'].includes(rel))};
  }
  return JSON.parse(execFileSync(engine.path,[],{input:JSON.stringify({graph,runs,snapshots}),
    encoding:'utf8',timeout:10000,maxBuffer:8*1024*1024,stdio:['pipe','pipe','pipe']}));
}
if(process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url))buildBridge();
