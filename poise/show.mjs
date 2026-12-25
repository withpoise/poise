// A read-only view over the same validated links as inspect. No test discovery
// by execution, no imports from the workspace and no implicit "latest" run.
import fs from 'node:fs';
import {dirname,join,relative,resolve} from 'node:path';
import {lastRun} from './project.mjs';
import {designLabel} from './screens.mjs';
import {directory} from './sources.mjs';
import {inspectSources,readDeclarations} from './inspect.mjs';
import {indexDocument} from './passages.mjs';

export const showUsage='poise show [FILE.md] [--rule ID] [--expand] [--run FILE | --last] [--markdown | --json]';
function options(args,json){
  const opts={};
  for(let i=0;i<args.length;i++){
    const arg=args[i];
    const key=arg.startsWith('-')?arg:'file';
    if(Object.hasOwn(opts,key))throw Error(showUsage);
    if(key==='file')opts.file=arg;
    else if(['--markdown','--expand','--last'].includes(key))opts[key]=true;
    else if(['--rule','--run'].includes(key)&&args[i+1]&&!args[i+1].startsWith('-'))opts[key]=args[++i];
    else throw Error(showUsage);
  }
  if(opts['--last'] && opts['--run'])throw Error(showUsage);
  if(json&&opts['--markdown'])throw Error(showUsage);
  return opts;
}

function savedEvidence(root,file,snapshots,last){
  if(!last&&!file)return {state:'not supplied'};
  const path=resolve(root,last?lastRun:file);
  if(last&&!fs.existsSync(path))throw Error('No local results. Run poise check --save first.');
  const run=JSON.parse(last?directory(root).read(lastRun):fs.readFileSync(path,'utf8'));
  if(last&&run?.incomplete)throw Error('The saved check did not finish. Rerun poise check --save.');
  if(!run?.snapshots||!Array.isArray(run.runs))throw Error('Expected a saved poise check --json report');
  if(Object.keys(run.snapshots).length!==Object.keys(snapshots).length||
    Object.entries(snapshots).some(([k,v])=>v!==run.snapshots[k]))return {state:'stale'};
  const results=new Map();
  for(const entry of run.runs){
    if(typeof entry?.key!=='string'||typeof entry.passed!=='boolean'||results.has(entry.key))
      throw Error('Invalid or duplicate check result');
    results.set(entry.key,entry);
  }
  function clip(key){
    const value=run.clips?.[key];
    if(!results.has(key)||typeof value!=='string'||!/[.](webm|mp4|mov)$/i.test(value))return null;
    const target=resolve(dirname(path),value);
    if(!fs.existsSync(target)||!fs.statSync(target).isFile())return null;
    const name=relative(fs.realpathSync(root),fs.realpathSync(target));
    return name.startsWith('../')?null:name;
  }
  return {state:'matching',results,clip,overall:typeof run.passed==='boolean'?run.passed:null};
}

export function showDocument(args,{root=process.cwd(),json=false}={}){
  const opts=options(args,json);
  const source=directory(root);
  const {config,entities,read}=readDeclarations(source);
  const docs=[...entities.values()].filter(r=>r.kind==='documents');
  const graph=inspectSources([{...source,read}]);
  const {locations,edges,snapshots}=graph;
  const prefix=config.repo+'/';
  const documents=docs.map(d=>({path:d.path,rules:graph.rules.filter(r=>r.source===d.path).length}))
    .sort((a,b)=>a.path.localeCompare(b.path));
  const select=opts['--rule'];
  const focus=select&&graph.rules.find(r=>r.key===select||r.key===prefix+select);
  if(select&&!focus)throw Error('Unknown rule '+select);
  const path=opts.file?.replace(/^\.\//,'')??focus?.source;
  if(!path){
    if(opts['--run']||opts['--last']||opts['--expand'])throw Error(showUsage);
    return {schema:1,documents};
  }
  if(!docs.some(d=>d.path===path))throw Error('Unknown document '+path+'. Run poise show to list registered documents.');
  if(focus&&focus.source!==path)throw Error('Rule belongs to '+focus.source);
  const evidence=savedEvidence(root,opts['--run'],snapshots,opts['--last']);
  const status=key=>evidence.results?.has(key)?(evidence.results.get(key).passed?'passed':'failed'):null;
  const failure=key=>{
    const entry=evidence.results?.get(key);
    return entry?.passed===false && typeof entry.detail==='string'?entry.detail:null;
  };
  const locate=key=>({key,...locations[key]});
  const byRule=new Map();
  const byStep=new Map(), relevant=new Map();
  for(const [a,rel,b] of edges){
    if(rel==='covers')byStep.set(a,b);
    if(rel==='relatesTo'){
      if(!relevant.has(a))relevant.set(a,[]);
      relevant.get(a).push(b);
    }
    const key=rel==='references'?a:b;
    if(!byRule.has(key))byRule.set(key,[]);
    byRule.get(key).push([rel,rel==='references'?b:a]);
  }
  const visits=new Map();
  for(const screen of graph.screens)for(const visit of screen.visits){
    if(!visits.has(visit.step))visits.set(visit.step,[]);
    visits.get(visit.step).push({key:screen.key,name:screen.name,platform:visit.platform,design:screen.design});
  }
  const steps=new Map();
  for(const journey of graph.journeys)journey.steps.forEach((key,i)=>{
    const check=byStep.get(key);
    const result=evidence.results?.get(journey.key);
    for(const rule of relevant.get(key)??[]){
      if(!steps.has(rule))steps.set(rule,[]);
      const outcomes=(journey.outcomes??[]).filter(o=>o.step===key&&o.rules.includes(rule)).map(o=>{
        const observations=result?.outcomes?.filter(item=>item.id===o.id)??[];
        const hit=observations.length===1?observations[0]:null;
        let state=null;
        if(o.review)state='review';
        else if(result){
          state=hit?.status==='passed' && hit.observed===o.occurrences?'passed':
            hit?.status==='failed'?'failed':'incomplete';
        }
        return {id:o.id,name:o.name,status:state,observed:hit?.observed,expected:o.occurrences};
      });
      steps.get(rule).push({journey:journey.key,name:journey.name,test:locate(journey.key),
        step:key,position:i+1,action:locations[key].name,check,screens:visits.get(key)??[],outcomes,
        journeyResult:status(journey.key),journeyFailure:failure(journey.key),recording:evidence.clip?.(journey.key)??null});
    }
  });
  const lines=read(path).split('\n');
  const endLines=new Map();
  for(const blocks of indexDocument(read(path)).passages.values())
    for(const block of blocks)endLines.set(block.line,block.line+block.text.split('\n').length-1);
  const rules=graph.rules.filter(r=>r.source===path).map(rule=>{
    const loc=locate(rule.key);
    const endLine=endLines.get(loc.line);
    if(rule.inline)lines[endLine-1]=lines[endLine-1].replace(/\s*<!--p:[a-z][a-z0-9_-]*-->\s*$/,'');
    const linked=type=>(byRule.get(rule.key)??[]).filter(([rel])=>rel===type).map(([,id])=>locate(id));
    const checks=linked('verifies').map(c=>({...c,result:status(c.key),failure:failure(c.key)}));
    return {...loc,id:rule.key.slice(prefix.length),text:rule.text,endLine,review:rule.review??false,
      features:linked('groups'),code:linked('implements'),checks,references:linked('references'),
      steps:(steps.get(rule.key)??[]).sort((a,b)=>a.journey.localeCompare(b.journey)||a.position-b.position)};
  }).sort((a,b)=>a.line-b.line);
  return {schema:1,path,snapshots,evidence:evidence.state,overall:evidence.overall??null,focus:focus?.key??null,
    text:focus?focus.text:lines.join('\n'),rules:focus?rules.filter(r=>r.key===focus.key):rules};
}

function label(s){
  return s.replace(/[\x00-\x1f\x7f-\x9f]/g,' ').replace(/[\\[\]<>*`]/g,'\\$&');
}
function link(name,path,line,markdown){
  if(!path)return label(name);
  if(!markdown)return (name===path?'':name+' · ')+path+(line?':'+line:'');
  const url=path.startsWith('https://')?path.replaceAll('(','%28').replaceAll(')','%29'):
    path.split('/').map(segment=>encodeURIComponent(segment).replaceAll('(','%28').replaceAll(')','%29')).join('/');
  return '['+label(name)+']('+url+(line?'#L'+line:'')+')';
}
function details(rule,md){
  const rows=[];
  const item=(kind,text)=>rows.push((md?'> - ':'    ')+kind+' · '+text);
  const file=loc=>link(loc.name??loc.path??loc.key,loc.path??(loc.key.startsWith('https://')?loc.key:null),loc.line,md);
  for(const feature of rule.features)item('Feature',file(feature));
  for(const code of rule.code)item('Code',file(code));
  const explain=message=>{
    const clean=message.replace(/[\x00-\x1f\x7f-\x9f]/g,' ');
    return md?label(clean):clean;
  };
  for(const test of rule.checks){
    item('Test'+(test.result?' · '+test.result:''),file(test));
    if(test.failure)item('Test failure',explain(test.failure));
  }
  for(const ref of rule.references)item('Context',file(ref));
  const explained=new Set();
  for(const step of rule.steps){
    item('Journey'+(step.journeyResult?' · '+step.journeyResult:''),link(step.name,step.test.path,step.test.line,md)
      +' · Step '+step.position+' · '+label(step.action));
    if(!step.outcomes.length && !step.check)item('Related rule','No outcome is linked to this rule here.');
    for(const o of step.outcomes){
      const status=o.status==='review'?'review needed':o.status??'not run';
      const count=status==='incomplete'?' ('+(o.observed??0)+' of '+o.expected+' observed)':'';
      item('Outcome · '+status+count,label(o.name));
    }
    if(step.journeyFailure&&!explained.has(step.journey)){
      item('Journey failure',explain(step.journeyFailure));
      explained.add(step.journey);
    }
    for(const screen of step.screens){
      const source=screen.design?' · '+designLabel(screen.design):'';
      item('Screen · '+screen.platform+source,link(screen.name,screen.design,null,md));
    }
    if(step.recording)item('Recording',link('Watch journey',step.recording,null,md));
  }
  return rows;
}

export function renderDocument(view,{expand=false,markdown=false}={}){
  if(view.documents)return view.documents.map(d=>link(d.path,d.path,null,markdown)+' · '+d.rules+' linked rule'+(d.rules===1?'':'s'))
    .join(markdown?'\n\n':'\n')||'No registered documents. Use poise link to connect a paragraph.';
  const out=[];
  if(view.evidence==='stale')out.push('Saved run differs from this checkout. Results and recordings hidden.','');
  if(typeof view.overall==='boolean')out.push('Saved project check · '+(view.overall?'passed':'blocked'),'');
  if(view.focus){
    const rule=view.rules[0];
    out.push((markdown?'## ':'')+label(rule.name),link(view.path,view.path,rule.line,markdown),'',rule.text);
  }
  const at=new Map();
  for(const rule of view.rules){
    if(!at.has(rule.endLine))at.set(rule.endLine,[]);
    at.get(rule.endLine).push(rule);
  }
  const lines=view.focus?['']:view.text.split('\n');
  lines.forEach((line,i)=>{
    if(!view.focus)out.push(line);
    for(const r of at.get(view.focus?view.rules[0].endLine:i+1)??[]){
      const open=expand||view.focus||markdown;
      const count=(n,s)=>n+' '+s+(n===1?'':'s');
      const outcomes=r.steps.reduce((sum,step)=>sum+step.outcomes.length,0);
      const info=[r.id,r.review?'Review required':null,count(r.code.length,'implementation'),
        count(r.checks.length,outcomes?'standalone test':'test'),count(new Set(r.steps.map(s=>s.journey)).size,'journey'),
        outcomes?count(outcomes,'outcome'):null].filter(Boolean).join(' · ');
      if(markdown)out.push('');
      out.push((markdown?'> ':'  ')+(open?'▾ ':'▸ ')+info);
      if(open)out.push(...details(r,markdown));
    }
  });
  if(!expand&&!view.focus&&view.rules.length&&!markdown)out.push('Expand with poise show --rule '+view.rules[0].id+' or add --expand to the document command.');
  return out.join('\n').trimEnd().replace(/[\x00-\x08\x0b-\x1f\x7f-\x9f]/g,'');
}
