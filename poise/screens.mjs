import fs from 'node:fs';
import {join} from 'node:path';
import {randomUUID} from 'node:crypto';
import {inspect,inspectSources} from './inspect.mjs';
import {evidenceMatch,isCurrent} from './evidence.mjs';
import {folder} from './project.mjs';
import {directory} from './sources.mjs';

export const screenUsage=`poise screen ID [--name NAME] [--parent ID] [--design URL]
                  [--platform NAME --step ID [--cue EVENT]] [--dry-run]
  poise screens [ROOT ...] [--screen ID] [--platform NAME] [--journey ID]
                [--rule ID] [--feature ID] [--run MANIFEST] [--json]`;

function options(args,allowed){
  const flags=new Map(), roots=[];
  for(let i=0;i<args.length;i++){
    const flag=args[i];
    if(!flag.startsWith('-')){roots.push(flag);continue;}
    if(!allowed.includes(flag)||flags.has(flag))throw Error('Unknown or repeated option '+flag);
    const value=flag==='--dry-run'?true:args[++i];
    if(!value||value[0]==='-')throw Error('Missing value for '+flag);
    flags.set(flag,value);
  }
  return {roots,...Object.fromEntries(flags)};
}

// Additive edits only. Validate the prospective graph before creating any files.
export function linkScreen(args,root=process.cwd()){
  const opts=options(args,['--name','--parent','--design','--step','--platform','--cue','--dry-run']);
  const [id]=opts.roots;
  if(opts.roots.length!==1||!/^[a-z][a-z0-9_-]*$/.test(id))throw Error(screenUsage);
  const step=opts['--step'],platform=opts['--platform'],cue=opts['--cue'];
  if(Boolean(step)!==Boolean(platform)||cue&&!step)throw Error('A visit requires --step and --platform together.');
  root=fs.realpathSync(root);
  const src=directory(root),dir='.poise/screens',name=id+'.json',file=dir+'/'+name;
  const path=join(root,file),parent=folder(root,dir);
  const exists=fs.lstatSync(path,{throwIfNoEntry:false});
  if(exists&&(!exists.isFile()||exists.nlink!==1))throw Error('Expected a regular file at '+file);
  const original=exists?src.read(file):null;
  const row=exists?JSON.parse(original):{id};
  if(!exists&&!opts['--name'])throw Error('Choose --name for a new screen.');
  let unchanged=Boolean(exists);
  for(const field of ['name','parent','design']){
    const value=opts['--'+field];
    if(!value||row[field]===value)continue;
    if(row[field]!==undefined)throw Error('Conflicting '+field+'. Edit '+file+' explicitly.');
    row[field]=value;
    unchanged=false;
  }
  if(step){
    const previous=row.visits?.find(v=>v.step===step&&v.platform===platform);
    if(!previous){
      (row.visits??=[]).push({step,platform,cue});
      unchanged=false;
    }else if(cue&&previous.cue!==cue){
      if(previous.cue)throw Error('Conflicting cue. Edit '+file+' explicitly.');
      previous.cue=cue;
      unchanged=false;
    }
  }
  const body=JSON.stringify(row,null,2)+'\n';
  inspectSources([{
    ...src,
    read:p=>p===file?body:src.read(p),
    list:p=>p==='.poise'?[...new Set([...src.list(p),'screens'])]:
      p===dir?[...new Set([...(fs.existsSync(parent)?src.list(dir):[]),name])]:src.list(p)
  }]);
  const result={file,unchanged,dryRun:Boolean(opts['--dry-run']),screen:row};
  if(unchanged||result.dryRun)return result;
  folder(root,dir,true);
  if(!exists)fs.writeFileSync(path,body,{flag:'wx'});
  else{
    const temp=path+'.'+randomUUID();
    fs.writeFileSync(temp,body,{flag:'wx',mode:exists.mode});
    try{
      if(src.read(file)!==original)throw Error('Screen changed during linking. Try again.');
      fs.renameSync(temp,path);
    }finally{fs.rmSync(temp,{force:true});}
  }
  return result;
}

function resolveKey(value,keys,kind){
  if(!value)return;
  const hits=[...keys].filter(key=>key===value||key.endsWith('/'+value));
  if(hits.length!==1)throw Error((hits.length?'Ambiguous ':'Unknown ')+kind+' '+value+'. Use repo/id.');
  return hits[0];
}

// A timestamp belongs to the supplied run, never to the screen declaration.
function playback(file,graph,platform){
  if(!file)return null;
  const run=JSON.parse(fs.readFileSync(file,'utf8'));
  if(run.schema!==1||!graph.journeys.some(j=>j.key===run.journey)||!run.snapshots||
     !run.playback?.t||typeof run.playback.t!=='object'||Array.isArray(run.playback.t))
    throw Error('Expected a Poise recording manifest for a journey in this project.');
  if(!platform||platform!==(run.platform??'web'))throw Error('Choose a matching --platform for --run.');
  if(Object.hasOwn(run.playback.t,'end')&&(!Number.isFinite(run.playback.t.end)||run.playback.t.end<0))
    throw Error('Invalid recording duration.');
  const current=isCurrent(evidenceMatch(run,graph),run,graph,run.journey);
  return {journey:run.journey,platform,current,times:run.playback.t};
}

export function queryScreens(args){
  const opts=options(args,['--screen','--platform','--journey','--rule','--feature','--run']);
  const graph=inspect(opts.roots.length?opts.roots:['.']);
  const platform=opts['--platform'],run=playback(opts['--run'],graph,platform);
  const screens=new Map(graph.screens.map(s=>[s.key,s]));
  const screen=resolveKey(opts['--screen'],screens.keys(),'screen');
  const journey=resolveKey(opts['--journey'],graph.journeys.map(j=>j.key),'journey');
  const rule=resolveKey(opts['--rule'],graph.rules.map(r=>r.key),'rule');
  const features=new Map(),groups=new Set(),covered=new Map(),relevant=new Map();
  for(const [from,rel,to] of graph.edges){
    if(rel==='covers')covered.set(from,to);
    if(rel==='relatesTo'){
      if(!relevant.has(from))relevant.set(from,[]);
      relevant.get(from).push(to);
    }
    if(rel==='groups'){
      groups.add(from);
      if(!features.has(to))features.set(to,[]);
      features.get(to).push(from);
    }
  }
  const feature=resolveKey(opts['--feature'],groups,'feature');
  const rules=new Map(graph.rules.map(r=>[r.key,r]));
  const steps=new Map();
  for(const j of graph.journeys)j.steps.forEach((s,i)=>{
    const check=covered.get(s),keys=relevant.get(s)??[],key=keys.length===1?keys[0]:undefined;
    steps.set(s,{journey:j.key,journeyName:j.name,position:i+1,action:graph.locations[s].name,
      check,rule:key,text:rules.get(key)?.text,review:keys.some(k=>rules.get(k).review),
      source:graph.locations[key],rules:keys,features:[...new Set(keys.flatMap(k=>features.get(k)??[]))]});
  });
  const result=[];
  for(const s of screens.values()){
    const path=[];
    for(let node=s;node;node=screens.get(node.parent))path.push({key:node.key,name:node.name});
    path.reverse();
    if(screen&&!path.some(node=>node.key===screen))continue;
    const visits=[];
    for(const visit of s.visits){
      const info=steps.get(visit.step);
      if(platform&&visit.platform!==platform||journey&&info.journey!==journey||
         rule&&!info.rules.includes(rule)||feature&&!info.features.includes(feature))continue;
      let seconds=null;
      if(run?.current&&run.journey===info.journey&&visit.cue&&Object.hasOwn(run.times,visit.cue)){
        seconds=run.times[visit.cue];
        if(!Number.isFinite(seconds)||seconds<0||seconds>run.times.end)throw Error('Invalid recording time for '+visit.cue);
      }
      visits.push({...visit,...info,seconds});
    }
    if(!visits.length&&(platform||journey||feature||rule))continue;
    result.push({...s,path,visits});
  }
  // Put each parent before its children, regardless of filename or display name.
  result.sort((a,b)=>{
    for(let i=0;i<Math.min(a.path.length,b.path.length);i++){
      const left=a.path[i].key,right=b.path[i].key;
      if(left!==right)return left<right?-1:1;
    }
    return a.path.length-b.path.length;
  });
  return {schema:1,snapshots:graph.snapshots,evidenceKey:graph.evidenceKey,evidenceKeys:graph.evidenceKeys,
    recording:run?{journey:run.journey,platform,current:run.current}:null,
    features:[...groups].sort().map(key=>({key,name:graph.locations[key].name})),screens:result};
}

// Display a source label without fetching a frame or changing the saved URL.
export function designLabel(url){
  const host=new URL(url).hostname;
  if(host==='figma.com'||host==='www.figma.com')return 'Figma';
  if(host==='paper.design'||host==='app.paper.design')return 'Paper';
  return 'Design';
}

export function printScreens(view){
  if(view.recording&&!view.recording.current)console.log('Recording is from a different snapshot. Seek times omitted.');
  if(!view.screens.length)console.log('No matching screens.');
  for(const s of view.screens){
    console.log(s.path.map(node=>node.name).join(' › ')+'  ['+s.key+']');
    if(s.design)console.log('  '+designLabel(s.design)+' · '+s.design);
    for(const v of s.visits){
      console.log('  '+v.platform+' · '+v.journeyName+' · '+v.position+'. '+v.action+
        (v.rules.length?' · '+v.rules.join(', '):'')+(v.seconds===null?'':' · '+v.seconds+'s'));
    }
    if(!s.visits.length)console.log('  No linked steps.');
  }
}
