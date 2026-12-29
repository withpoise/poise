// Reconciliation only changes external links. The normal verifier always uses
// the exact expression, never this more permissive comparison.
import fs from 'node:fs';
import {join} from 'node:path';
import {randomUUID} from 'node:crypto';
import {isDeepStrictEqual as equal} from 'node:util';
import {readDeclarations} from './inspect.mjs';
import {parseTargets} from './targets.mjs';
import {directory,gitTree} from './sources.mjs';

import {substitutions} from './substitutions.mjs';
function selected(repo,journey){
  const {path,name}=journey.test;
  const tests=parseTargets(path,repo.read(path),substitutions)
    .filter(t=>t.runner==='playwright' && t.name===name);
  if(tests.length===1)return tests[0];
}

function contract(journey){
  return JSON.parse(JSON.stringify(journey,(k,v)=>k==='fingerprint'?undefined:v));
}

function plan(previous,current,old,journey){
  const key=current.config.repo+'/'+journey.id;
  const rows=[], result={key,path:journey.test.path,rows};
  const outcomes=j=>j.steps.flatMap(s=>s.outcomes??[]);
  const before=old && selected(previous,old), after=journey && selected(current,journey);
  const same=before && after && before.fingerprint===after.fingerprint &&
    before.assertions.length===after.assertions.length;
  if(!same){
    result.review='test-changed';
    if(before && after){
      const a=before.source.split('\n'), b=after.source.split('\n');
      let n=0;
      while(n<a.length && a[n]===b[n])n++;
      result.firstDifference={before:a[n]?.trim(),after:b[n]?.trim(),line:after.line+n};
    }
  }
  const used=new Set();
  const priorOutcomes=outcomes(old);
  for(const [i,o] of outcomes(journey).entries()){
    const prior=priorOutcomes[i], fp=prior.fingerprint;
    if(used.has(fp))throw Error('Repeated base mapping in '+key);
    used.add(fp);
    const row={id:o.id,name:o.name,status:'review'};
    rows.push(row);
    const matches=(test,value)=>test?.assertions.filter(a=>a.fingerprint===value)??[];
    const originals=matches(before,fp);
    if(prior.sourceCount){
      // Only accept intact groups. Never guess which duplicate moved or changed.
      const hits=matches(after,fp);
      if(originals.length!==prior.sourceCount || originals.some(a=>a.helper)){
        row.reason='unresolved-base';continue;
      }
      row.before=originals[0];
      if(o.fingerprint!==fp || hits.length!==prior.sourceCount || hits.some(a=>a.helper)){
        row.reason='group-changed';continue;
      }
      row.status='stable';row.after=hits[0];continue;
    }
    if(originals.length!==1){row.reason='unresolved-base';continue;}
    row.before=originals[0];
    const hits=matches(after,fp);
    const corresponding=after?.assertions[before.assertions.indexOf(row.before)];
    if(hits.length>1){row.reason='ambiguous';row.candidates=hits;continue;}
    if(hits.length===1 && (!same || hits[0]===corresponding) && o.fingerprint===fp){
      row.status='stable';row.after=hits[0];continue;
    }
    if(!same){
      row.reason=o.fingerprint!==fp?'mapping-changed':'changed-or-missing';
      if(corresponding && before.assertions.length===after.assertions.length &&
         !matches(before,corresponding.fingerprint).length &&
         matches(after,corresponding.fingerprint).length===1)row.suggestion=corresponding;
      continue;
    }
    const next=corresponding.fingerprint;
    if(matches(after,next).length!==1){row.reason='ambiguous';continue;}
    if(hits.length || matches(before,next).length){row.reason='competing-expression';continue;}
    if(o.fingerprint!==fp && o.fingerprint!==next){row.reason='mapping-changed';continue;}
    row.after=corresponding;
    row.status=o.fingerprint===next?'updated':'repairable';
  }
  return result;
}

function sidecar(source,id,rows){
  const dir='.poise/journeys';
  for(const name of source.list(dir)){
    if(!name.endsWith('.json'))continue;
    const path=dir+'/'+name, text=source.read(path), data=JSON.parse(text);
    if(data.id!==id)continue;
    let updated=text;
    for(const row of rows.filter(r=>r.status==='repairable')){
      const old=JSON.stringify(row.before.fingerprint);
      if(updated.split(old).length!==2)throw Error('Cannot safely replace fingerprint for '+row.id);
      updated=updated.replace(old,JSON.stringify(row.after.fingerprint));
    }
    return {path,text,updated};
  }
  throw Error('Missing journey '+id);
}

function save(root,source,changes){
  const staged=[];
  try{
    for(const {path,updated} of changes){
      const file=join(root,path), temp=file+'.'+randomUUID()+'.tmp';
      fs.writeFileSync(temp,updated,{flag:'wx',mode:fs.statSync(file).mode});
      staged.push({file,temp});
    }
    for(const {path,text,test,body} of changes){
      if(source.read(path)!==text || source.read(test).replaceAll('\r\n','\n')!==body)
        throw Error('Inputs changed during reconciliation. Run it again.');
    }
    for(const {file,temp} of staged)fs.renameSync(temp,file);
  }finally{
    for(const {temp} of staged)fs.rmSync(temp,{force:true});
  }
}

export function reconcileOutcomes(root,base,apply=false){
  const source=directory(root), previous=readDeclarations(base), current=readDeclarations(source);
  if(previous.config.repo!==current.config.repo)throw Error('repository identity mismatch');
  const journeys=[], changes=[];
  const mapped=j=>j.test.runner==='playwright' && j.steps.some(s=>s.outcomes?.length);
  const ids=new Set([...previous.journeys,...current.journeys].filter(mapped).map(j=>j.id));
  for(const id of [...ids].sort()){
    const old=previous.journeys.find(j=>j.id===id), journey=current.journeys.find(j=>j.id===id);
    if(!old || !journey || !equal(contract(old),contract(journey))){
      journeys.push({key:current.config.repo+'/'+id,review:'journey-changed',rows:[]});
      continue;
    }
    const result=plan(previous,current,old,journey);
    journeys.push(result);
    if(result.rows.some(r=>r.status==='review'))result.review??='unresolved-link';
    if(apply && !result.review && result.rows.some(r=>r.status==='repairable')){
      const file=sidecar(source,id,result.rows),test=journey.test.path;
      if(file.text.replaceAll('\r\n','\n')!==current.files.get(file.path))throw Error('Journey changed during reconciliation');
      changes.push({...file,test,body:current.read(test)});
      for(const row of result.rows)if(row.status==='repairable')row.status='repaired';
    }
  }
  save(root,source,changes);
  const rows=journeys.flatMap(j=>j.rows);
  const counts=Object.fromEntries(['stable','repairable','repaired','updated','review'].map(
    status=>[status,rows.filter(r=>r.status===status).length]));
  return {base:base.commit??'directory',journeys,counts,review:journeys.filter(j=>j.review).length,
    files:changes.map(c=>c.path)};
}

export function outcomeCommand(params,json){
  const args=[...params];
  const apply=args.includes('--apply');
  if(apply)args.splice(args.indexOf('--apply'),1);
  if(args.includes('--outcomes'))args.splice(args.indexOf('--outcomes'),1);
  const root=args.length&&!args[0].startsWith('-')?args.shift():'.';
  if(args.length && (args.length!==2 || !['--base','--base-dir'].includes(args[0]) || !args[1] || args[1].startsWith('--')))
    throw Error('Usage: poise reconcile [ROOT] --outcomes [--base REF | --base-dir PATH] [--apply] [--json]');
  const base=args[0]==='--base-dir'?directory(args[1]):gitTree(root,args[1]??'HEAD');
  const report=reconcileOutcomes(root,base,apply);
  if(json)console.log(JSON.stringify(report,null,2));
  else{
    for(const j of report.journeys){
      console.log(j.key+(j.review?' · review required ('+j.review+')':''));
      if(j.firstDifference){
        const {line,before,after}=j.firstDifference;
        console.log('  First change · '+j.path+':'+line);
        if(before)console.log('    - '+before);
        if(after)console.log('    + '+after);
      }
      for(const r of j.rows){
        const label=j.review && r.status==='stable'?'expression unchanged':r.status;
        console.log('  '+label+' · '+r.name+(r.reason?' ('+r.reason+')':''));
        if(r.status==='stable')continue;
        if(r.before)console.log('    - '+r.before.source);
        if(r.after)console.log('    + '+r.after.source);
        if(r.suggestion)console.log('    ? '+r.suggestion.source+' · '+j.path+':'+r.suggestion.line);
      }
    }
    console.log(report.files.length+' journey files updated. '+report.review+' journeys need review.');
    if(report.counts.repairable && !apply)console.log('Repeat with --apply to update unambiguous journeys.');
    if(report.files.length)console.log('Run poise check again for fresh evidence.');
  }
  if(report.review || report.counts.repairable)process.exitCode=1;
}
