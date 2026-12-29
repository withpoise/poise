import {sha} from './passages.mjs';
import {inspectSources} from './inspect.mjs';
import {directory} from './sources.mjs';
import {verifyReceipt} from './decisions.mjs';

const ensure=(ok,message)=>{if(!ok)throw Error(message);};
function documents(source,dir){
  if(!source.list('.poise').includes(dir))return [];
  const folder='.poise/'+dir;
  return source.list(folder).sort().filter(f=>f.endsWith('.json')).map(name=>{
    const path=folder+'/'+name,original=source.read(path);
    return {path,original,data:JSON.parse(original)};
  });
}
function anchors(source,repo){
  const index=new Map();
  for(const doc of documents(source,'links'))for(const rule of doc.data.rules??[]){
    if(!rule.anchor.inline)continue;
    const key=repo+'/'+rule.id;
    ensure(!index.has(key),'Duplicate baseline '+key);
    index.set(key,{doc,anchor:rule.anchor});
  }
  return index;
}

// The signed proposal retains the exact before/after paragraphs. An archive
// adds only references to the approving decision and its reviewed run.
export function prepareArchive({root,source,graph,item,view,saved,dryRun,replace,path,refresh}){
  const reasons=[];
  const id=item.id,a=view.approval;
  if(a.status!=='approved')reasons.push('Decision · '+a.status+(a.reason?' · '+a.reason:''));
  if(view.overlaps.length)reasons.push('Resolve or withdraw other proposals on the same rules first.');
  if(view.rules.some(r=>r.state!=='applied'))reasons.push('Apply the exact proposal first.');
  if(view.evidence!=='passed')reasons.push('Evidence · '+view.evidence);
  if(view.state!=='verified'||view.reviewRequired||saved.run?.reviewHeads?.[id]!==a.head||
      !saved.run?.executionPassed||saved.run.selection||!['exact','equivalent'].includes(saved.match)||saved.changes)
    reasons.push('Run a passing poise check --require-review '+id+' --save against this decision.');
  const result={schema:1,operation:'archive',id,dryRun,reasons,rules:item.rules,revision:view.revision,
    runId:view.runId,approval:a,summary:view.summary};
  if(reasons.length)return {...result,blocked:true,state:'archive blocked'};
  const index=anchors(source,Object.keys(graph.snapshots)[0]);
  const writes=new Map();
  for(const rule of item.rules){
    const row=index.get(rule.key);
    ensure(row&&row.anchor.paragraph===sha(rule.before),'Accepted baseline changed for '+rule.key);
    row.anchor.paragraph=sha(rule.after);
    writes.set(row.doc.path,row.doc);
  }
  const archive={version:1,revision:view.revision,decision:a.head,reviewedRun:a.reviewedRun};
  const original=source.read(path);
  ensure(JSON.stringify(JSON.parse(original))===JSON.stringify(item),'Proposal changed during archive.');
  writes.set(path,{original,data:{...item,archive}});
  for(const doc of writes.values()){
    const indent=doc.original.match(/\n([ \t]+)"/)?.[1]??0;
    doc.next=JSON.stringify(doc.data,null,indent)+(doc.original.endsWith('\n')?'\n':'');
    if(doc.original.includes('\r\n'))doc.next=doc.next.replaceAll('\n','\r\n');
  }
  const projected=inspectSources([{...source,read:p=>writes.get(p)?.next??source.read(p)}]);
  ensure(projected.evidenceKey&&projected.evidenceKey===graph.evidenceKey&&
    JSON.stringify(projected.evidenceKeys)===JSON.stringify(graph.evidenceKeys),
    'Promotion would change executable inputs. Check declared adapter inputs.');
  ensure(item.rules.every(r=>projected.rules.some(p=>p.key===r.key&&!p.review&&p.text===r.after)),
    'Projected baseline does not match the reviewed change.');
  if(!dryRun){
    const fresh=refresh();
    ensure(!fresh.blocked&&fresh.approval.head===a.head&&fresh.runId===view.runId&&
      fresh.revision===view.revision&&!fresh.overlaps.length,'Review changed during archive. Refresh.');
    const committed=[];
    try{
      for(const [file,doc] of writes){
        replace(root,file,doc.original,doc.next);
        committed.push(file);
      }
    }catch(error){
      for(const file of committed.reverse()){
        const doc=writes.get(file);
        replace(root,file,doc.next,doc.original);
      }
      throw error;
    }
  }
  return {...result,archive,files:[...writes.keys()],blocked:false,
    state:dryRun?'ready to archive':'archived locally',evidencePreserved:true};
}

// Compare to an independently selected Git tree. Local metadata cannot
// authorise a baseline edit. Every new receipt also triggers a full review
// gate on the combined checkout, including the latest shared decision.
export function archiveDelta(root,base){
  const source=directory(root),repo=JSON.parse(base.read('.poise/config.json')).repo;
  ensure(repo===JSON.parse(source.read('.poise/config.json')).repo,'Project differs from archive base.');
  const prior=anchors(base,repo),current=anchors(source,repo);
  const old=new Map(documents(base,'changes').filter(d=>d.data.archive).map(d=>[d.path,d]));
  const claimed=new Set(),ids=[];
  for(const {path,data} of documents(source,'changes')){
    if(old.has(path)){
      ensure(JSON.stringify(old.get(path).data)===JSON.stringify(data),'Archived change was edited · '+path);
      const {archive,...proposal}=data;
      verifyReceipt(root,proposal,archive);
      old.delete(path);
    }else if(data.archive){
      ensure(path==='.poise/changes/'+data.id+'.json','Invalid archive path.');
      ids.push(data.id);
      for(const r of data.rules){
        ensure(!claimed.has(r.key)&&prior.get(r.key)?.anchor.paragraph===sha(r.before)&&
          current.get(r.key)?.anchor.paragraph===sha(r.after),'Archive does not advance the trusted baseline · '+r.key);
        claimed.add(r.key);
      }
    }
  }
  ensure(!old.size,'Previously archived change was removed.');
  for(const [key,row] of prior)ensure(claimed.has(key)||current.get(key)?.anchor.paragraph===row.anchor.paragraph,
    'Unapproved baseline change or removal · '+key);
  return {base:base.commit,changes:ids,rules:[...claimed]};
}
