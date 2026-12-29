// A read-only view over the same validated links as inspect. No test discovery
// by execution, no imports from the workspace and no implicit "latest" run.
import fs from 'node:fs';
import {dirname,join,relative,resolve} from 'node:path';
import {lastRun,nativeProject} from './project.mjs';
import {designLabel} from './screens.mjs';
import {directory} from './sources.mjs';
import {evidenceMatch,isCurrent,observationKey} from './evidence.mjs';
import {coverageChanges} from './coverage.mjs';

export const showUsage='poise show [FILE.md] [--rule ID] [--expand] [--run FILE | --last] [--markdown | --json]';
export function savedEvidence(root,file,graph,last,live){
  if(!last&&!file&&!live)return {state:'not supplied'};
  const path=resolve(root,live?'check.json':last?lastRun:file);
  if(last&&!fs.existsSync(path))throw Error('No local results. Run poise check --save first.');
  const run=live??JSON.parse(last?directory(root).read(lastRun):fs.readFileSync(path,'utf8'));
  if(run?.incomplete)throw Error('The saved check did not finish. Rerun poise check --save.');
  if(!run?.snapshots||!Array.isArray(run.runs))throw Error('Expected a saved poise check --json report');
  const match=evidenceMatch(run,graph);
  if(!match)return {state:'stale'};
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
  const changes=coverageChanges(graph,run);
  const stale=key=>!isCurrent(match,run,graph,key,changes);
  return {state:'matching',match,results,clip,stale,changes,run,
    overall:!changes && match!=='scoped' && typeof run.passed==='boolean'?run.passed:null};
}

// Keep the report and the document reader on the same per-rule verdict.
export function outcomeEvidence(evidence,key,o,rule){
  const result=evidence.results?.get(key);
  const observations=result?.outcomes?.filter(item=>item.id===o.id)??[];
  const expired=evidence.stale?.(observationKey(key,o.id,rule))??evidence.state==='stale';
  const hit=!expired && observations.length===1?observations[0]:null;
  let state=null;
  if(o.review)state='review';
  else if(result&&!expired){
    state=hit?.status==='passed' && hit.observed===o.occurrences?'passed':
      hit?.status==='failed'?'failed':'incomplete';
  }
  return {id:o.id,name:o.name,status:state,stale:expired,observed:hit?.observed,expected:o.occurrences};
}

export function showDocument(args,{root=process.cwd(),json=false}={}){
  const markdown=args.filter(arg=>arg==='--markdown').length;
  if(markdown>1 || (json&&markdown) || args.includes('--root'))throw Error(showUsage);
  return nativeProject('show',args.filter(arg=>arg!=='--markdown'),root);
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
    item('Test'+(test.stale?' · stale':test.result?' · '+test.result:'')+(test.reusedFrom?' (reused)':''),file(test));
    if(test.failure)item('Test failure',explain(test.failure));
  }
  for(const ref of rule.references)item('Context',file(ref));
  const explained=new Set();
  for(const step of rule.steps){
    item('Journey'+(step.journeyStale?' · rerun needed':step.journeyResult?' · '+step.journeyResult:'')+(step.reusedFrom?' (reused)':''),link(step.name,step.test.path,step.test.line,md)
      +' · Step '+step.position+' · '+label(step.action));
    if(!step.outcomes.length && !step.check)item('Related rule','No outcome is linked to this rule here.');
    for(const o of step.outcomes){
      const status=o.status==='review'?'review needed':o.stale?'stale':o.status??'not run';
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
  if(view.documents){
    const rows=view.documents.map(d=>link(d.path,d.path,null,markdown)+' · '+d.rules+' linked rule'+(d.rules===1?'':'s'));
    if(!rows.length)rows.push('No registered documents. Use poise link to connect a paragraph.');
    if(view.counts)rows.push(view.counts.checks+' checks · '+view.counts.journeys+' journeys · '+view.counts.screens+' screens');
    return rows.join(markdown?'\n\n':'\n');
  }
  const out=[];
  if(view.evidence==='stale')out.push('Saved run differs from this checkout. Results and recordings hidden.','');
  else if(view.evidenceMatch==='scoped')out.push('Showing saved evidence for unchanged inputs. Rerun the project check for a current verdict.','');
  if(view.evidenceMatch==='equivalent')out.push('Using saved evidence · file layout changed, evidence inputs match. Tests were not rerun.','');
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
