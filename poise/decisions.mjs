// Decisions use Ed25519 keys pinned by an external policy. Repository data
// can never choose a signing key, reviewer eligibility or the trusted policy.
import fs from 'node:fs';
import {isAbsolute,join,relative} from 'node:path';
import {createPrivateKey,createPublicKey,randomUUID,sign,verify} from 'node:crypto';
import {createInterface} from 'node:readline/promises';
import {sha} from './passages.mjs';
import {folder} from './project.mjs';
import {observationKey} from './evidence.mjs';
import {initializeLedger,readLedger,publishRecord} from './review-git.mjs';
import {directory} from './sources.mjs';

const ensure=(condition,message)=>{if(!condition)throw Error(message);};
const canonical=value=>JSON.stringify(value,(_,v)=>v&&typeof v==='object'&&!Array.isArray(v)
  ?Object.fromEntries(Object.keys(v).sort().map(k=>[k,v[k]])):v);
const digest=value=>sha(canonical(value));
const identifier=s=>typeof s==='string'&&/^[a-z][a-z0-9_-]*$/.test(s);
const keyId=key=>key.export({type:'spki',format:'der'}).toString('base64');
const changesPath=id=>'.poise/decisions/'+id;
function external(root,path){
  ensure(isAbsolute(path)&&relative(fs.realpathSync(root),fs.realpathSync(path)).startsWith('../')&&
    fs.lstatSync(path).isFile(),'Use an absolute, ordinary file outside the project.');
  return fs.readFileSync(path,'utf8');
}
export function trustedPolicy(root,repo){
  const path=process.env.POISE_REVIEW_POLICY;
  if(!path)return null;
  const data=JSON.parse(external(root,path));
  ensure(data.version===1&&data.repo===repo&&['self','peer'].includes(data.mode)&&
    data.reviewers&&typeof data.reviewers==='object'&&!Array.isArray(data.reviewers),'Invalid review policy or project.');
  const reviewers=new Map();
  for(const [name,pem] of Object.entries(data.reviewers)){
    ensure(identifier(name)&&typeof pem==='string'&&pem.startsWith('-----BEGIN PUBLIC KEY-----'),'Expected reviewer and public key.');
    const key=createPublicKey(pem);
    ensure(key.asymmetricKeyType==='ed25519'&&!reviewers.has(keyId(key)),'Expected unique Ed25519 reviewer keys.');
    reviewers.set(keyId(key),name);
  }
  ensure(reviewers.size,'No reviewers configured.');
  if(Object.hasOwn(data,'ledger'))ensure(data.ledger?.remote&&data.ledger?.genesis,'Invalid review ledger policy.');
  return {data,reviewers};
}

function history(root,id){
  ensure(identifier(id),'Invalid change ID.');
  const path=folder(root,changesPath(id));
  if(!fs.existsSync(path))return validateChain(id,[]);
  const files=fs.readdirSync(path).filter(s=>s.endsWith('.json')).sort();
  return validateChain(id,files.map((name,i)=>{
    const file=join(path,name);
    ensure(name===filename(i)&&fs.lstatSync(file).isFile(),'Non-contiguous decision history for '+id);
    return JSON.parse(fs.readFileSync(file,'utf8'));
  }));
}
function validateChain(id,records,policy){
  let head=null,latest=null;
  const hashes=[];
  for(const record of records){
    const {decision:d,signature}=record;
    ensure(d?.version===1&&d.change===id&&d.previous===head&&['approved','changes requested'].includes(d.action),
      'Invalid decision chain for '+id);
    if(policy)ensure(d.repo===policy.data.repo&&d.ledger===policy.data.ledger.genesis,'Review belongs to another ledger.');
    const key=createPublicKey({key:Buffer.from(d.publicKey,'base64'),type:'spki',format:'der'});
    ensure(key.asymmetricKeyType==='ed25519'&&keyId(key)===d.publicKey&&
      verify(null,Buffer.from(canonical(d)),key,Buffer.from(signature,'base64')),'Invalid review signature for '+id);
    head=digest(record);
    hashes.push(head);
    latest=d;
  }
  return {head,latest,count:records.length,hashes,records};
}
const filename=i=>String(i+1).padStart(8,'0')+'.json';
// Bind a historical receipt to what was actually signed. A subsequent
// change can alter the working copy without rewriting this record.
export function verifyReceipt(root,proposal,archive){
  const {hashes,records}=history(root,proposal.id);
  const signed=records[hashes.indexOf(archive.decision)]?.decision;
  ensure(signed?.action==='approved'&&signed.revision===archive.revision&&
    signed.run===archive.reviewedRun&&signed.parts.proposal===digest(proposal),
    'Missing or mismatched archive decision for '+proposal.id);
}
function eligible(policy,id,reviewer){
  if(!policy||!reviewer)return false;
  if(policy.data.mode==='self')return true;
  const author=policy.data.authors?.[id];
  return identifier(author)&&author!==reviewer;
}

// Reuse the execution keys rather than file positions, commit IDs, or videos.
// For a failed rerun we still know the previously observed file dependencies.
function scope(view,item,graph,policy,previous){
  const keys=graph.evidenceKeys;
  ensure(keys,'Review requires a single project without imports.');
  const outcomes=view.rules.flatMap(r=>(r.current?.outcomes??[]).map(o=>observationKey(o.journey,o.id,r.key)));
  const entries=[...view.checks,...view.journeys.map(j=>j.key),...outcomes].sort().map(key=>[key,keys.entries[key]]);
  const inputs={};
  for(const j of view.journeys){
    if(!keys.coverage?.targets[j.key])continue;
    const paths=j.status==='passed'&&j.files?j.files:Object.keys(previous?.observed?.[j.key]??{});
    inputs[j.key]=Object.fromEntries(paths.map(path=>[path,keys.coverage.files[path]??null]));
  }
  const author=policy?.data.authors?.[item.id]??null;
  const policyId=policy?digest({repo:policy.data.repo,mode:policy.data.mode,reviewers:policy.data.reviewers,author,
    ledger:policy.data.ledger?.genesis}):null;
  const parts={proposal:digest(item),policy:policyId,bindings:digest([entries,view.rules.map(r=>r.current?.text)]),runtime:digest(inputs)};
  return {revision:digest(['poise-review-v1',parts]),parts,observed:inputs};
}

function compareHistory(root,id,policy,local){
  if(!policy?.data.ledger)return null;
  if(!policy.remote){
    const snapshot=readLedger(root,policy.data.ledger,policy.data.repo);
    const histories=new Map();
    for(const [change,records] of snapshot.byId)histories.set(change,validateChain(change,records,policy));
    policy.remote={tip:snapshot.tip,histories};
  }
  const remote=policy.remote.histories.get(id)??validateChain(id,[]);
  const common=Math.min(local.count,remote.count);
  const status=local.hashes.slice(0,common).some((hash,i)=>hash!==remote.hashes[i])?'diverged':
    local.count<remote.count?'behind':local.count>remote.count?'unpublished':'current';
  return {status,tip:policy.remote.tip,head:remote.head,count:remote.count,
    latest:remote.latest?.action??null,localCount:local.count};
}

function saveRecord(root,id,index,record){
  const dir=folder(root,changesPath(id),true);
  const name=filename(index),tmp=join(dir,randomUUID()+'.tmp');
  fs.writeFileSync(tmp,JSON.stringify(record,null,2)+'\n',{flag:'wx',mode:0o600});
  try{fs.linkSync(tmp,join(dir,name));}finally{fs.unlinkSync(tmp);}
  return changesPath(id)+'/'+name;
}

export function reviewsCommand(args,root=process.cwd()){
  const [op,id,remote]=args;
  const {repo}=JSON.parse(directory(root).read('.poise/config.json'));
  ensure(typeof repo==='string'&&repo.length>0&&!/[\x00-\x1f]/.test(repo),'Invalid project.');
  if(op==='init'&&args.length===3&&id==='--remote'){
    const ledger=initializeLedger(root,repo,remote);
    return {schema:1,ledger,message:'Pin this ledger in the external review policy. Protect the poise-reviews branch.'};
  }
  ensure(op==='sync'&&args.length===2&&identifier(id),'Usage: poise reviews sync ID or poise reviews init --remote URL');
  const policy=trustedPolicy(root,repo);
  ensure(policy?.data.ledger,'Configure a trusted review ledger first.');
  const local=history(root,id),ledger=compareHistory(root,id,policy,local);
  ensure(['current','behind'].includes(ledger.status),'Local history '+ledger.status+'. Refusing to overwrite decisions.');
  const records=policy.remote.histories.get(id)?.records??[];
  for(let i=local.count;i<records.length;i++)saveRecord(root,id,i,records[i]);
  const restored=records.length-local.count;
  return {schema:1,id,restored,tip:ledger.tip,message:'Restored '+restored+' decision(s) for '+id+'. Review again.'};
}

export function evaluateReview(root,item,graph,saved,view,policy){
  const local=history(root,item.id);
  const {head,latest,count}=local;
  let ledger;
  try{ledger=compareHistory(root,item.id,policy,local);}
  catch{ledger={status:'unavailable',localCount:count};}
  const issue=ledger&&ledger.status!=='current';
  const scopeInfo=scope(view,item,graph,policy,latest);
  const {revision,parts}=scopeInfo;
  const changed=latest?Object.keys(parts).filter(k=>latest.parts[k]!==parts[k]):[];
  const trusted=latest&&policy?.reviewers.get(latest.publicKey)===latest.reviewer&&eligible(policy,item.id,latest.reviewer);
  const status=issue?'history '+ledger.status:!policy?'unconfigured':!latest?'pending':!trusted?'ineligible':
    latest.revision!==revision?'reopened':latest.action;
  const approval={status,mode:policy?.data.mode??null,changed,head,count,ledger,
    reviewer:trusted?latest.reviewer:null,at:trusted?latest.at:null,reason:trusted?latest.reason:null,
    reviewedRun:trusted?latest.run:null};
  const applied=view.status==='open'&&view.rules.every(r=>r.state==='applied')&&!view.overlaps.some(o=>o.divergent);
  const clean=applied&&view.evidence==='passed'&&!view.rules.some(r=>r.current?.outcomes.some(o=>o.status==='review'));
  const ready=!!policy&&clean&&saved.run?.executionPassed===true&&!!saved.run?.id&&!saved.run.selection&&
    ['exact','equivalent'].includes(saved.match)&&!saved.changes;
  const gate=clean&&status==='approved';
  // A prior green project check belongs to the exact decision it validated.
  if(ledger&&view.projectPassed===true&&(issue||saved.run?.reviewHeads?.[item.id]!==head))view.projectPassed=null;
  let state=view.state;
  if(applied&&policy&&clean)state=gate?(view.projectPassed===true?'verified':'project check required'):
    status==='changes requested'?status:'review required';
  if(issue)state=status;
  return {...view,revision,approval,state,canApprove:!!ready&&!issue&&status!=='approved',reviewRequired:policy?!gate:view.reviewRequired,
    runId:saved.run?.id??null,summary:saved.match==='scoped'||saved.changes?null:saved.run?.summary??null,
    ...(policy?{scope:scopeInfo}:{})};
}

export function enforceReview(result,ids,views){
  const approved=new Set();
  result.decisions=[];
  for(const id of ids){
    const v=views.find(view=>view.id===id);
    ensure(v,'Unknown change '+id);
    const satisfies=v.approval.status==='approved'&&!v.reviewRequired;
    if(satisfies)for(const r of v.rules)approved.add(r.key);
    result.decisions.push({change:id,revision:v.revision,approval:v.approval,evidence:v.evidence,satisfies});
  }
  const remaining=(result.review??[]).filter(key=>!approved.has(key));
  if(remaining.length)result.review=remaining;
  else delete result.review;
  result.passed=result.executionPassed&&!remaining.length&&result.decisions.every(d=>d.satisfies);
}

export async function decide(command,args,load,{root=process.cwd()}={}){
  const [id,...flags]=args,opts={};
  for(let i=0;i<flags.length;i+=2){
    const f=flags[i],v=flags[i+1];
    ensure(['--revision','--key','--reason'].includes(f)&&v?.trim()&&!Object.hasOwn(opts,f),'Invalid review arguments.');
    opts[f]=v;
  }
  const approve=command==='approve';
  ensure(identifier(id)&&opts['--revision']&&opts['--key']&&(approve||opts['--reason']),
    'Supply a change, --revision DIGEST, --key PATH and a --reason for requested changes.');
  const read=()=>{
    const view=load(id);
    ensure(view.revision===opts['--revision'],'Stale review revision. Refresh before deciding.');
    ensure(view.status==='open'&&view.scope,'An open change and POISE_REVIEW_POLICY are required.');
    ensure(!view.approval.ledger||view.approval.ledger.status==='current','Review history is not current. Refresh and sync first.');
    ensure(!approve||view.approval.status!=='approved','Already approved.');
    ensure(!approve||view.canApprove,'Resolve overlaps and run a fresh passing poise check --save first.');
    return view;
  };
  const initial=read();
  const repo=initial.rules[0].key.split('/')[0];
  const policy=trustedPolicy(root,repo);
  ensure(process.stdin.isTTY&&process.stderr.isTTY,'A reviewer must confirm in an interactive terminal.');
  const key=createPrivateKey(external(root,opts['--key']));
  ensure(key.asymmetricKeyType==='ed25519','Expected an Ed25519 key.');
  const publicKey=keyId(createPublicKey(key));
  const reviewer=policy.reviewers.get(publicKey);
  ensure(eligible(policy,id,reviewer),'Reviewer is not eligible under this policy.');
  const action=approve?'approved':'changes requested';
  const rl=createInterface({input:process.stdin,output:process.stderr});
  try{
    const safe=value=>String(value).replace(/[\x00-\x1f\x7f-\x9f\u202a-\u202e\u2066-\u2069]/g,' ');
    const lines=[safe(initial.title),...initial.rules.flatMap(r=>['- '+safe(r.before),'+ '+safe(r.after)]),
      ...initial.journeys.map(j=>safe(j.name)+' · '+j.status),
      'Evidence · '+initial.evidence,'Reviewer · '+reviewer,'Revision · '+initial.revision];
    if(opts['--reason'])lines.push(safe(opts['--reason']));
    if(policy.data.ledger)lines.push('Publish signed decision to poise-reviews · '+policy.data.ledger.genesis);
    if(approve&&process.env.POISE_INTEGRATION)lines.push('Configured integration executable · '+safe(process.env.POISE_INTEGRATION));
    process.stderr.write(lines.join('\n')+'\n');
    const phrase=command+' '+id;
    ensure(await rl.question('Confirm by typing "'+phrase+'": ')===phrase,'Decision cancelled.');
  }finally{rl.close();}
  const view=read();
  ensure(view.approval.head===initial.approval.head&&view.runId===initial.runId&&
    view.approval.ledger?.tip===initial.approval.ledger?.tip,'Review changed while waiting. Refresh.');
  const decision={version:1,change:id,repo,action,reviewer,publicKey,previous:view.approval.head,
    ledger:policy.data.ledger?.genesis,
    at:new Date().toISOString(),reason:opts['--reason']??null,run:view.runId,...view.scope};
  const record={decision,signature:sign(null,Buffer.from(canonical(decision)),key).toString('base64')};
  const tip=policy.data.ledger?publishRecord(root,policy.data.ledger,repo,view.approval.ledger.tip,record):undefined;
  let path;
  try{path=saveRecord(root,id,view.approval.count,record);}
  catch(e){if(tip)throw Error('Decision published. Local receipt failed. Run poise reviews sync '+id);throw e;}
  return {schema:1,change:id,revision:view.revision,action,reviewer,path,tip};
}
