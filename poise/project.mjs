import {spawnSync} from 'node:child_process';
import {verifier} from './stele-bridge.mjs';
import fs from 'node:fs';
import {randomBytes} from 'node:crypto';
import {extname,join,relative,resolve} from 'node:path';
import {directory} from './sources.mjs';
import {readDeclarations} from './inspect.mjs';
import {fileURLToPath} from 'node:url';

export const linkUsage='poise link FILE.md:LINE --code FILE[#EXPORT] --test "FILE[#TEST TITLE]" [--id ID] [--dry-run]';
const unique=prefix=>prefix+'_'+randomBytes(6).toString('hex');
function ensure(ok,message){if(!ok)throw Error(message);}

import {folder,localCache} from './cache.mjs';
export {folder,localCache};
// Keep evidence out of the committed link files. Invalidate the previous result
// before running, so an interrupted check cannot leave a green result behind.
export const lastRun='.poise/.local/last-check.json';
// Read the previous local run before beginRun marks a new save incomplete.
// A missing or unreadable cache is never a reason to skip work.
export function previousRun(path){
  try{
    const saved=JSON.parse(directory(path).read(lastRun));
    if(saved?.incomplete || typeof saved?.id!=='string' || !/^run_[a-f0-9]+$/.test(saved.id) ||
      typeof saved.passed!=='boolean'||!Array.isArray(saved.runs))return null;
    return saved;
  }catch{return null;}
}
export function localClip(root,path){
  if(typeof path!=='string'||!/[.](webm|mov|mp4)$/i.test(path))return;
  try{
    const file=fs.realpathSync(path);
    if(!relative(fs.realpathSync(root),file).startsWith('../')&&fs.statSync(file).isFile())return file;
  }catch{ /* The runner may have removed the recording. */ }
}
export function beginRun(path){
  const root=fs.realpathSync(path);
  const config=join(folder(root,'.poise'),'config.json');
  ensure(fs.lstatSync(config,{throwIfNoEntry:false})?.isFile(),'Run poise init first.');
  const dir=localCache(root);
  const write=data=>{
    const temp=join(folder(root,'.poise/.local'),unique('check'));
    fs.writeFileSync(temp,JSON.stringify(data)+'\n',{mode:0o600,flag:'wx'});
    try{fs.renameSync(temp,join(root,lastRun));}
    finally{fs.rmSync(temp,{force:true});}
  };
  const id=unique('run');
  const events=[];
  write({id,incomplete:true,events,pid:process.pid});
  const finish=({runs,snapshots,evidenceKey,evidenceKeys,nativeAdapter,nativeDigest,clips,passed,selection,executionPassed,summary,review,decisions})=>{
    // Playwright may clean its output directory on the next filtered run.
    // Preserve external output once. Project-owned run directories are stable.
    let dest;
    for(const [key,path] of Object.entries(clips??{})){
      const file=localClip(root,path);
      if(!file){delete clips[key];continue;}
      if(file.startsWith(dir+'/runs/'))continue;
      dest??=fs.mkdtempSync(folder(root,'.poise/.local/runs',true)+'/run-');
      const copy=join(dest,unique('clip')+extname(file));
      fs.copyFileSync(file,copy,fs.constants.COPYFILE_EXCL);
      clips[key]=copy;
    }
    const current=JSON.parse(directory(root).read(lastRun));
    ensure(current.id===id,'Another saved check replaced this run. Retry poise check --save.');
    const reviewHeads=decisions&&Object.fromEntries(decisions.filter(d=>d.satisfies).map(d=>[d.change,d.approval.head]));
    write({id,runs,snapshots,evidenceKey,evidenceKeys,nativeAdapter,nativeDigest,clips,passed,selection,executionPassed,summary,review,events,reviewHeads});
  };
  finish.progress=event=>{
    if(JSON.parse(directory(root).read(lastRun)).id!==id)throw Error('Another check replaced this run.');
    events.push(event);
    write({id,incomplete:true,events,pid:process.pid});
  };
  return finish;
}

export function initProject(args){
  const ci=args.includes('--ci');
  const paths=args.filter(x=>x!=='--ci');
  ensure(paths.length<=1 && !paths[0]?.startsWith('-') && paths.length+Number(ci)===args.length,
    'Usage: poise init [PATH] [--ci]');
  const requested=resolve(paths[0]??'.');
  // Keep the existing schema check on reinitialisation until schema validation
  // has also moved into the engine. Only Go creates or modifies project files.
  if(fs.existsSync(join(requested,'.poise','config.json')))readDeclarations(directory(requested));
  const {checkPath}=verifier();
  if(!checkPath)throw Error('Build the native Poise engine before initialising a project.');
  const result=spawnSync(checkPath,['init',requested,...(ci?['--ci']:[])],{encoding:'utf8'});
  if(result.error)throw result.error;
  if(result.status!==0)throw Error(JSON.parse(result.stderr).error);
  return JSON.parse(result.stdout);
}

export function nativeProject(command,args,root){
  const {checkPath}=verifier();
  if(!checkPath)throw Error('Build the native Poise engine before using '+command+'.');
  const discovery=fileURLToPath(new URL('./discovery.mjs',import.meta.url));
  const result=spawnSync(checkPath,[command,'--discovery',process.execPath,discovery,'--',...args],{
    cwd:root,encoding:'utf8',maxBuffer:16*1024*1024
  });
  if(result.error)throw result.error;
  if(result.status!==0)throw Error(JSON.parse(result.stderr).error);
  return JSON.parse(result.stdout);
}

export function linkRule(args,root=process.cwd()){
  if(args.includes('--root'))throw Error('Usage: '+linkUsage);
  return nativeProject('link',args,root);
}
