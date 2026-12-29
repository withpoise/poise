// Open proposals are versioned separately from executable graph inputs.
// Apply edits Markdown. Archive promotes verified wording without editing prose.
import fs from 'node:fs';
import {join,dirname} from 'node:path';
import {randomUUID} from 'node:crypto';
import {Ajv} from './deps.mjs';
import schema from './schema/change.schema.json' with {type:'json'};
import {inspectSources} from './inspect.mjs';
import {directory,gitTree} from './sources.mjs';
import {folder} from './project.mjs';
import {sha,indexDocument} from './passages.mjs';
import {coverageReport} from './coverage-report.mjs';
import {savedEvidence} from './show.mjs';
import {trustedPolicy,evaluateReview,verifyReceipt} from './decisions.mjs';
import {prepareArchive} from './archive.mjs';

export const changeUsage='poise changes [--all] [--check] [--last | --run FILE]\n'+
  '  poise change open ID --title TITLE [--intent WHY] [--base REF] [--rule ID --text TEXT ...]\n'+
  '  poise change ID [--last | --run FILE]\n'+
  '  poise change resolve A B --as ID --title TITLE [--intent WHY] [--rule ID --text TEXT ...]\n'+
  '  poise change apply ID [--from PARENT] [--dry-run]\n'+
  '  poise change close ID --reason TEXT\n'+
  '  poise change archive ID [--dry-run]\n'+
  '  poise check --archive-base REF [--save]\n'+
  '  poise review ID [--last | --run FILE] or poise review ID --watch --json\n'+
  '  poise review ID --merged-in REF      Check the receipt on a trusted Git target\n'+
  '  poise reviews init --remote URL or poise reviews sync ID\n'+
  '  poise approve ID --revision DIGEST --key PATH\n'+
  '  poise request-changes ID --revision DIGEST --key PATH --reason TEXT\n'+
  '  poise check --require-review ID [--save]';
const dir='.poise/changes';
const valid=new Ajv().compile(schema);
const requireThat=(ok,message=changeUsage)=>{if(!ok)throw Error(message);};
const unique=items=>[...new Set(items)].sort();
const reserved=['open','resolve','apply','close','archive'];
const file=id=>dir+'/'+id+'.json';
function parse(command,args){
  const op=command==='change'?(reserved.includes(args[0])?args.shift():'show'):command;
  const id=op==='changes'?null:args.shift();
  const other=op==='resolve'?args.shift():null;
  const allowed={
    changes:['--all','--check','--last','--run'],show:['--last','--run'],review:['--last','--run'],
    archive:['--dry-run'],apply:['--dry-run','--from'],close:['--reason'],open:['--base','--title','--intent','--rule'],
    resolve:['--as','--title','--intent','--rule']
  };
  const opts={},edits=[];
  const take=()=>{
    const s=args.shift();
    requireThat(s?.trim()&&!s.startsWith('--'));
    return s.trim();
  };
  while(args.length){
    const flag=args.shift();
    requireThat(allowed[op].includes(flag)&&!Object.hasOwn(opts,flag));
    if(flag==='--rule'){
      const key=take();
      requireThat(args.shift()==='--text');
      edits.push({key,after:take()});
    }else opts[flag]=['--last','--all','--check','--dry-run'].includes(flag)||take();
  }
  requireThat((op==='changes'||id)&&!(opts['--last']&&opts['--run']));
  if(op==='resolve')requireThat(other&&other!==id&&opts['--as']);
  if(op==='close')requireThat(opts['--reason']);
  if(op==='open'||op==='resolve')requireThat(opts['--title']);
  return {op,id,other,opts,edits};
}

function validate(item,repo){
  requireThat(valid(item),'Invalid change declaration · '+JSON.stringify(valid.errors?.[0]));
  requireThat(!reserved.includes(item.id),'Reserved change ID '+item.id);
  const keys=new Set();
  for(const {key,before,after} of item.rules){
    requireThat(key.startsWith(repo+'/')&&!keys.has(key),'Foreign or repeated rule '+key);
    keys.add(key);
    requireThat(before!==after&&after===after.trim()&&!after.includes('<!--p:')&&!after.includes('\r'),
      'Supply changed prose without a rule marker for '+key);
    const blocks=[...indexDocument(after).passages.values()].flat();
    requireThat(blocks.length===1&&blocks[0].text===after,'Expected one Markdown paragraph for '+key);
  }
}

// A resolution stores both immutable parent digests. Editing an older proposal
// must never let a prior decision silently suppress its new wording.
function load(root,source,repo){
  folder(root,dir);
  const items=new Map(),superseded=new Map(),archives=new Map();
  if(source.list('.poise').includes('changes')){
    for(const name of source.list(dir).sort()){
      if(!name.endsWith('.json'))continue;
      const path=dir+'/'+name;
      requireThat(fs.lstatSync(join(root,path)).isFile(),'Expected ordinary change file '+path);
      const item=JSON.parse(source.read(path));
      validate(item,repo);
      requireThat(file(item.id)===path,'Change ID must match '+path);
      if(item.archive){
        requireThat(!item.closed,'Archived proposal cannot be withdrawn.');
        archives.set(item.id,item.archive);
        delete item.archive;
        verifyReceipt(root,item,archives.get(item.id));
      }
      items.set(item.id,item);
    }
  }
  for(const item of items.values()){
    const included=new Set(item.rules.map(r=>r.key));
    for(const parent of item.resolves??[]){
      const prior=items.get(parent.id);
      requireThat(prior&&prior!==item&&!prior.closed&&!archives.has(prior.id)&&sha(JSON.stringify(prior))===parent.digest,
        'Missing or changed proposal '+parent.id+' in resolution '+item.id);
      requireThat(!superseded.has(parent.id),'Competing resolutions of '+parent.id);
      requireThat(prior.rules.every(r=>included.has(r.key)),'Resolution drops rules from '+parent.id);
      superseded.set(parent.id,item.id);
    }
  }
  return {items,superseded,archives};
}

function replace(root,path,original,text){
  const dest=join(root,path),temp=join(dirname(dest),'.poise-'+randomUUID());
  const stat=fs.lstatSync(dest);
  requireThat(stat.isFile()&&directory(root).read(path)===original,'Concurrent edit to '+path);
  fs.writeFileSync(temp,text,{flag:'wx',mode:stat.mode});
  try{
    requireThat(directory(root).read(path)===original,'Concurrent edit to '+path);
    fs.renameSync(temp,dest);
  }finally{fs.rmSync(temp,{force:true});}
}

function resolveRules(parents,edits){
  const merged=new Map(),different=new Set();
  for(const p of parents)for(const r of p.rules){
    const existing=merged.get(r.key);
    if(existing){
      requireThat(existing.before===r.before,'Different baselines for '+r.key+'. Reconcile their starting text first.');
      if(existing.after!==r.after)different.add(r.key);
    }
    merged.set(r.key,r);
  }
  requireThat(merged.size<parents[0].rules.length+parents[1].rules.length,'No shared rule to resolve.');
  for(const [key,after] of edits){
    requireThat(different.delete(key),'No divergent wording to resolve for '+key);
    merged.set(key,{...merged.get(key),after});
  }
  requireThat(!different.size,'Supply --rule ID --text TEXT for '+[...different].join(', '));
  return [...merged.values()];
}

function apply(root,source,graph,item,dryRun,parent){
  const original=new Map(),planned=new Map();
  const rules=[];
  for(const edit of item.rules){
    const row=graph.rules.find(r=>r.key===edit.key);
    if(row?.text===edit.after)continue;
    const fromParent=parent?.rules.some(r=>r.key===edit.key&&r.after===row?.text);
    requireThat(row?.inline&&((row.text===edit.before&&!row.review)||fromParent),
      'Rule has drifted or lacks an inline ID · '+edit.key);
    rules.push({...edit,before:row.text});
    const path=row.source;
    requireThat(/\.md$/i.test(path)&&!path.split('/').some(s=>s==='.git'||s==='.poise'),
      'Only registered Markdown documents can be edited · '+path);
    if(!original.has(path))original.set(path,source.read(path));
    if(!planned.has(path))planned.set(path,[]);
    const id=edit.key.split('/')[1];
    const block=[...indexDocument(original.get(path)).passages.values()].flat()
      .find(b=>b.line===graph.locations[edit.key].line);
    requireThat(block?.text.endsWith('<!--p:'+id+'-->'),'Rule moved during apply · '+edit.key);
    planned.get(path).push({line:block.line,count:block.text.split('\n').length,text:edit.after+' <!--p:'+id+'-->'});
  }
  const writes=new Map();
  for(const [path,edits] of planned){
    const body=original.get(path),eol=body.includes('\r\n')?'\r\n':'\n';
    const lines=body.split(eol);
    for(const change of edits.sort((a,b)=>b.line-a.line))
      lines.splice(change.line-1,change.count,...change.text.split('\n'));
    writes.set(path,lines.join(eol));
  }
  const projected=inspectSources([{...source,read:path=>writes.get(path)??source.read(path)}]);
  for(const r of item.rules)requireThat(projected.rules.some(x=>x.key===r.key&&x.text===r.after),
    'Could not verify proposed text for '+r.key);
  const committed=[];
  if(!dryRun){
    try{
      for(const [path,text] of writes){
        replace(root,path,original.get(path),text);
        committed.push(path);
      }
    }catch(error){
      for(const path of committed.reverse())replace(root,path,writes.get(path),original.get(path));
      throw error;
    }
  }
  return {schema:1,id:item.id,dryRun,documents:[...writes.keys()],rules,
    reviewRequired:projected.rules.filter(r=>r.review).map(r=>r.key)};
}

function describe(item,graph,report,overlaps,superseded,saved){
  const rules=item.rules.map(edit=>{
    const row=report.rules.find(r=>r.key===edit.key);
    const state=!row?'missing':row.text===edit.after?'applied':row.text===edit.before?'proposed':'diverged';
    return {...edit,state,current:row??null};
  });
  const targets=new Set(rules.map(r=>r.key));
  const steps=new Set(graph.edges.filter(([,rel,key])=>rel==='relatesTo'&&targets.has(key)).map(([step])=>step));
  const journeys=report.journeys.filter((j,i)=>graph.journeys[i].steps.some(s=>steps.has(s))).map(j=>{
    const failures=report.rules.flatMap(r=>r.outcomes.filter(o=>o.journey===j.key&&o.status==='failed')
      .map(o=>({rule:r.key,id:o.id,name:o.name})));
    const recording=['passed','failed'].includes(j.status)?saved.clip?.(j.key)??null:null;
    return {...j,failures,recording};
  });
  const screens=graph.screens.filter(s=>s.visits.some(v=>steps.has(v.step)));
  const conflicts=overlaps.filter(o=>o.changes.includes(item.id));
  const status=item.closed?'closed':superseded?'superseded':'open';
  const drift=rules.some(r=>['missing','diverged'].includes(r.state));
  const applied=rules.every(r=>r.state==='applied');
  const gaps=unique(rules.flatMap(r=>r.current?.gaps??[]).concat(journeys.map(j=>j.status)))
    .filter(x=>x!=='passed'&&x!=='review');
  const evidence=!applied?'proposal untested':gaps.includes('failed')?'failed':gaps.length?'incomplete':'passed';
  const reviewRequired=rules.some(r=>r.current?.review||r.current?.gaps.includes('review'));
  const state=status!=='open'?status:drift?'baseline changed':conflicts.some(o=>o.divergent)?'overlap':
    !applied?'proposed':evidence!=='passed'?'evidence '+evidence:reviewRequired?'review required':
    report.overall!==true?'project check required':'verified';
  return {id:item.id,title:item.title,intent:item.intent,base:item.base,status,state,closed:item.closed,
    supersededBy:superseded,resolves:item.resolves?.map(p=>p.id),overlaps:conflicts,rules,journeys,screens,
    implementation:unique(rules.flatMap(r=>r.current?.declared.map(d=>d.path)??[])),
    checks:unique(rules.flatMap(r=>r.current?.checks.map(c=>c.key)??[])),
    outcomes:rules.reduce((n,r)=>n+(r.current?.outcomes.length??0),0),
    evidence,reviewRequired,projectPassed:report.overall};
}

export function changeCommand(command,args,{root=process.cwd(),live,gateIds}={}){
  const {op,id,other,opts,edits}=parse(command,[...args]);
  const source=directory(root),graph=inspectSources([source]);
  const [repo]=Object.keys(graph.snapshots);
  const {items,superseded,archives}=load(root,source,repo);
  const get=key=>{
    const row=items.get(key);
    requireThat(row,'Unknown change '+key);
    return row;
  };
  const open=key=>!get(key).closed&&!superseded.has(key)&&!archives.has(key);
  const active=key=>{
    requireThat(open(key),'Change is no longer open · '+key);
    return get(key);
  };
  const editsByKey=new Map();
  for(const {key,after} of edits){
    const qualified=key.includes('/')?key:repo+'/'+key;
    requireThat(!editsByKey.has(qualified),'Repeated rule '+key);
    editsByKey.set(qualified,after);
  }
  if(op==='open'||op==='resolve'){
    const proposal={format:1,id:opts['--as']??id,title:opts['--title'],intent:opts['--intent']};
    requireThat(!items.has(proposal.id),'Change already exists · '+proposal.id);
    if(op==='resolve'){
      const parents=[active(id),active(other)];
      proposal.rules=resolveRules(parents,editsByKey);
      proposal.resolves=parents.map(p=>({id:p.id,digest:sha(JSON.stringify(p))}));
    }else{
      const base=opts['--base']&&gitTree(root,opts['--base']);
      const prior=base?inspectSources([base]):graph;
      if(base){
        requireThat(Object.hasOwn(prior.snapshots,repo),'Different project at base.');
        proposal.base=base.commit;
      }
      if(!edits.length&&base){
        for(const row of graph.rules){
          const old=prior.rules.find(r=>r.key===row.key);
          if(old&&old.text!==row.text)editsByKey.set(row.key,row.text);
        }
      }
      requireThat(editsByKey.size,'Specify --rule ID --text TEXT or use --base REF with changed wording.');
      proposal.rules=[...editsByKey].map(([key,after])=>{
        const row=prior.rules.find(r=>r.key===key);
        requireThat(row?.inline,'Expected existing inline rule '+key);
        requireThat(!row.review,'Unreviewed baseline for '+key+'. Select an accepted --base REF.');
        return {key,before:row.text,after};
      });
    }
    proposal.rules.sort((a,b)=>a.key<b.key?-1:1);
    validate(proposal,repo);
    folder(root,dir,true);
    fs.writeFileSync(join(root,file(proposal.id)),JSON.stringify(proposal,null,2)+'\n',{flag:'wx'});
    return {schema:1,created:file(proposal.id),...proposal};
  }
  if(op==='close'){
    const item=active(id),original=source.read(file(id));
    requireThat(JSON.stringify(JSON.parse(original))===JSON.stringify(item),'Concurrent change to '+id);
    replace(root,file(id),original,JSON.stringify({...item,closed:opts['--reason']},null,2)+'\n');
    return {schema:1,id,closed:opts['--reason']};
  }
  const byRule=new Map();
  for(const item of items.values())if(open(item.id))for(const r of item.rules){
    if(!byRule.has(r.key))byRule.set(r.key,[]);
    byRule.get(r.key).push({id:item.id,before:r.before,after:r.after});
  }
  const overlaps=[];
  for(const key of [...byRule.keys()].sort()){
    const rows=byRule.get(key);
    if(rows.length>1)overlaps.push({rule:key,changes:rows.map(r=>r.id),proposals:rows,
      divergent:unique(rows.map(r=>JSON.stringify([r.before,r.after]))).length>1});
  }
  if(op==='apply'){
    const item=active(id);
    const conflict=overlaps.find(o=>o.divergent&&o.changes.includes(id));
    requireThat(!conflict,'Resolve overlapping changes before applying '+id+' · '+conflict?.rule);
    const parent=opts['--from']&&get(opts['--from']);
    requireThat(!parent||superseded.get(parent.id)===id,'--from must name a direct parent of '+id);
    return apply(root,source,graph,item,!!opts['--dry-run'],parent);
  }
  if(live)requireThat(JSON.stringify(live.snapshots)===JSON.stringify(graph.snapshots),'Inputs changed during verification');
  const saved=savedEvidence(root,opts['--run'],graph,opts['--last']||op==='archive',live);
  const report=coverageReport([],{root,graph,saved});
  const policy=trustedPolicy(root,repo);
  const detail=item=>{
    const view=evaluateReview(root,item,graph,saved,describe(item,graph,report,overlaps,superseded.get(item.id),saved),policy);
    const archive=archives.get(item.id);
    if(!archive)return view;
    const valid=view.approval.head===archive.decision&&view.revision===archive.revision&&!view.reviewRequired;
    return {...view,status:'archived',state:'archived',archive,canApprove:false,reviewRequired:!valid};
  };
  if(op==='archive'){
    const item=active(id);
    return prepareArchive({root,source,graph,item,view:detail(item),saved,dryRun:!!opts['--dry-run'],
      replace,path:file(id),refresh:()=>changeCommand('review',[id,'--last'],{root})});
  }
  if(gateIds)return gateIds.map(id=>detail(get(id)));
  if(op==='changes'){
    const changes=[...items.values()].filter(item=>opts['--all']||open(item.id)).map(item=>{
      const view=detail(item);
      return {id:view.id,title:view.title,status:view.status,state:view.state,supersededBy:view.supersededBy,
        rules:view.rules.map(r=>r.key),checks:view.checks,journeys:view.journeys.map(j=>j.key),outcomes:view.outcomes};
    });
    const blocked=!!opts['--check']&&(overlaps.some(o=>o.divergent)||changes.some(c=>c.status==='open'&&c.state==='baseline changed'));
    return {schema:1,changes,overlaps,blocked};
  }
  const view=detail(get(id));
  const accepted=view.status==='archived'&&!view.reviewRequired&&view.projectPassed===true;
  return {schema:1,...view,blocked:op==='review'&&view.state!=='verified'&&!accepted};
}

export function renderChange(view){
  const lines=[];
  if(view.operation==='archive'){
    lines.push(view.id+' · '+view.state,...view.reasons);
    for(const r of view.rules)lines.push(r.key,'- '+r.before,'+ '+r.after);
    if(!view.blocked)lines.push('Evidence preserved · '+view.runId,...view.files);
  }else if(view.created)lines.push('Opened '+view.id+' · '+view.created,'Markdown unchanged. Inspect with poise change '+view.id);
  else if(view.documents){
    lines.push((view.dryRun?'Would update ':'Updated ')+view.documents.length+' document(s)',...view.documents);
    for(const rule of view.rules)lines.push(rule.key,'- '+rule.before,'+ '+rule.after);
    if(!view.dryRun)lines.push('Run poise check --save. No approval recorded.');
  }else if(view.changes){
    lines.push('Open changes · '+view.changes.filter(c=>c.status==='open').length);
    for(const c of view.changes)lines.push('',c.id+' · '+c.title+' · '+c.state+(c.supersededBy?' by '+c.supersededBy:''),
      '  '+[ [c.rules.length,'rule'],[c.checks.length,'check'],[c.journeys.length,'journey'],[c.outcomes,'outcome'] ]
        .map(([n,label])=>n+' '+label+(n===1?'':'s')).join(' · '));
  }else if(!view.rules)lines.push('Closed '+view.id+' · '+view.closed);
  else{
    lines.push(view.id+' · '+view.title+' · '+view.state);
    if(view.intent)lines.push(view.intent);
    if(view.archive)lines.push('Archived revision · '+view.archive.revision,'Approved run · '+view.archive.reviewedRun);
    if(view.resolves)lines.push('Resolves '+view.resolves.join(', '));
    if(view.supersededBy)lines.push('Superseded by '+view.supersededBy);
    if(view.closed)lines.push('Closed · '+view.closed);
    for(const r of view.rules){
      lines.push('',r.key+' · '+r.state,'- '+r.before,'+ '+r.after);
      if(r.state==='diverged')lines.push('Working copy · '+r.current.text);
    }
    lines.push('','Proposal evidence · '+view.evidence,'Working copy');
    for(const path of view.implementation)lines.push('  Declared implementation · '+path);
    for(const r of view.rules)for(const c of r.current?.checks??[])lines.push('  Check · '+c.status+' · '+c.key);
    for(const j of view.journeys){
      lines.push('  Journey · '+j.status+' · '+j.key+' · '+j.name,'    '+j.test.path);
      for(const r of view.rules)for(const o of r.current?.outcomes??[])
        if(o.journey===j.key)lines.push('    '+o.status+' · '+o.name);
      for(const f of j.failures)if(!view.rules.some(r=>r.key===f.rule))
        lines.push('    failed · '+f.rule+' · '+f.name);
      if(j.recording)lines.push('    Recording · '+j.recording);
    }
    for(const s of view.screens)lines.push('  Screen · '+s.name+(s.design?' · '+s.design:''));
    lines.push('Decision · '+[view.approval.status,view.approval.reviewer,view.approval.reason].filter(Boolean).join(' · '));
    const ledger=view.approval.ledger;
    if(ledger){
      lines.push('Git history · '+ledger.status+' · local '+ledger.localCount+' · shared '+(ledger.count??'unknown'));
      if(ledger.latest)lines.push('Latest shared decision · '+ledger.latest);
      if(ledger.status==='behind')lines.push('Restore missing decisions with poise reviews sync '+view.id);
    }
    if(view.approval.changed.length)lines.push('Changed · '+view.approval.changed.join(', '));
    if(view.reviewRequired)lines.push('Review required. A passing test does not approve the wording.');
    lines.push('Revision · '+view.revision);
  }
  for(const o of view.overlaps??[]){
    lines.push('',(o.divergent?'Different proposals':'Same proposal')+' · '+o.rule);
    for(const p of o.proposals)lines.push('  '+p.id+' · '+p.after);
  }
  return lines.join('\n').replace(/[\x00-\x08\x0b-\x1f\x7f-\x9f]/g,'');
}
