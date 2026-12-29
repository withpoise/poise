import {test} from 'node:test';
import assert from 'node:assert/strict';
import {generateKeyPairSync} from 'node:crypto';
import {execFileSync,spawn,spawnSync} from 'node:child_process';
import fs from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {createInterface} from 'node:readline';
import {Interface} from 'node:readline/promises';
import {changeCommand} from './changes.mjs';
import {decide,reviewsCommand} from './decisions.mjs';
import {publishRecord,readLedger} from './review-git.mjs';
import {example} from './inspect.mjs';

const cli=join(import.meta.dirname,'cli.mjs');
function project(t){
  const dir=fs.realpathSync(fs.mkdtempSync(join(tmpdir(),'poise-review-')));
  const root=join(dir,'project'),key=join(dir,'key'),policyPath=join(dir,'policy');
  const old=process.env.POISE_REVIEW_POLICY;
  process.env.POISE_REVIEW_POLICY=policyPath;
  t.after(()=>{
    if(old===undefined)delete process.env.POISE_REVIEW_POLICY;
    else process.env.POISE_REVIEW_POLICY=old;
    fs.rmSync(dir,{recursive:true,force:true});
  });
  fs.cpSync(join(example,'journeys'),root,{recursive:true});
  const {publicKey,privateKey}=generateKeyPairSync('ed25519');
  fs.writeFileSync(key,privateKey.export({format:'pem',type:'pkcs8'}),{mode:0o600});
  const policy=(mode='peer',author='author',ledger)=>fs.writeFileSync(policyPath,JSON.stringify({version:1,repo:'trips',mode,ledger,
    authors:{price:author},reviewers:{pilot:publicKey.export({format:'pem',type:'spki'})}}));
  policy();
  const run=(cmd,...args)=>changeCommand(cmd,args,{root});
  const view=()=>run('review','price','--last');
  const check=(code,...extra)=>{
    const p=spawnSync(process.execPath,[cli,'check','--save','--json',...extra],
      {cwd:root,env:{...process.env,NODE_TEST_CONTEXT:undefined},encoding:'utf8'});
    assert.equal(p.status,code,p.stderr+p.stdout.slice(0,250));
    return JSON.parse(p.stdout||p.stderr);
  };
  const doc=join(root,'docs/trips.md');
  const open=(id,rule,text)=>run('change','open',id,'--title','Update '+id,'--rule',rule,'--text',text);
  open('price','rounding','The organiser pays the extra cent.');
  run('change','apply','price');
  const sign=(revision,command='approve')=>decide(command,['price','--key',key,'--revision',revision,
    ...(command==='approve'?[]:['--reason','Check the example'])],view,{root});
  return {dir,root,policy,sign,check,view,doc,open,run};
}

// Only mock the terminal at the test boundary. No CLI switch disables confirmation.
function terminal(t,answer){
  for(const stream of [process.stdin,process.stderr]){
    const descriptor=Object.getOwnPropertyDescriptor(stream,'isTTY');
    Object.defineProperty(stream,'isTTY',{configurable:true,value:true});
    t.after(()=>{if(descriptor)Object.defineProperty(stream,'isTTY',descriptor);else delete stream.isTTY;});
  }
  t.mock.method(Interface.prototype,'question',async prompt=>answer(prompt));
}
const gate=['--require-review','price'];

function protectedReviews(t){
  const p=project(t),remote=join(p.dir,'trusted.git');
  execFileSync('git',['init','-q','--bare',remote]);
  const {ledger}=reviewsCommand(['init','--remote',remote],p.root);
  p.policy('peer','author',ledger);
  const receipt=n=>join(p.root,'.poise/decisions/price/0000000'+n+'.json');
  return {...p,ledger,receipt,sync:()=>reviewsCommand(['sync','price'],p.root)};
}

function archiveProject(t){
  const p=protectedReviews(t);
  terminal(t,prompt=>prompt.includes('request-changes')?'request-changes price':'approve price');
  const git=(...args)=>execFileSync('git',['-c','user.name=Trial','-c','user.email=trial@example.org',...args],{cwd:p.root});
  git('init','-q');
  git('add','.poise/links','.poise/config.json');
  git('commit','-qm','Initial accepted anchors');
  const archive=(...args)=>p.run('change','archive','price',...args);
  const links=join(p.root,'.poise/links/trips.json');
  const proposal=join(p.root,'.poise/changes/price.json');
  return {...p,git,links,proposal,archive};
}

test('archive preserves evidence and starts the next draft at the accepted paragraph',async t=>{
  const {root,archive,check,view,doc,sign,open,run,links,proposal,git}=archiveProject(t);
  check(1);
  assert.equal(archive('--dry-run').blocked,true);
  const revision=view().revision;
  await sign(revision);
  assert.equal(archive().blocked,true);
  const before=check(0,...gate);
  const original=fs.readFileSync(links,'utf8');
  const text=fs.readFileSync(doc,'utf8');
  const receipt=fs.readFileSync(join(root,'.poise/decisions/price/00000001.json'),'utf8');
  const preview=archive('--dry-run');
  assert.equal(preview.blocked,false);
  assert.equal(fs.readFileSync(links,'utf8'),original);
  const result=archive();
  assert.equal(result.evidencePreserved,true);
  assert.equal(result.archive.decision,preview.archive.decision);
  assert.equal(fs.readFileSync(doc,'utf8'),text);
  assert.equal(fs.readFileSync(join(root,'.poise/decisions/price/00000001.json'),'utf8'),receipt);
  assert.equal(view().revision,revision);
  assert.equal(view().runId,result.runId);
  assert.equal(view().status,'archived');
  assert.equal(view().blocked,false);
  assert.deepEqual(run('changes').changes,[]);
  assert.equal(run('changes','--all').changes[0].status,'archived');
  assert.throws(archive,/no longer open/);
  const next=open('new-rule','rounding','The payer covers any extra cent.');
  assert.equal(next.rules[0].before,'The organiser pays the extra cent.');
  assert.equal(run('change','new-rule','--last').evidence,'proposal untested');
  const plan=check(0,'--affected');
  assert.deepEqual(plan.selection.run,[]);
  assert.equal(plan.evidenceKey,before.evidenceKey);
  const fresh=check(0,'--archive-base','HEAD');
  assert.deepEqual(fresh.archives.changes,['price']);
  assert.equal(fresh.decisions[0].satisfies,true);
  git('add','.poise/links','.poise/changes/price.json');
  git('commit','-qm','Promote price');
  run('change','apply','new-rule');
  assert.equal(run('change','new-rule','--last').summary,null);
  const changed=check(1,'--affected');
  assert.deepEqual(changed.selection.run,['trips/extra_cent','trips/share']);
  assert.deepEqual(changed.selection.reuse,['trips/reader','trips/history']);
  fs.unlinkSync(proposal);
  assert.match(check(2,'--archive-base','HEAD').error,/removed/);
});

test('reject direct accept edits, mismatched archives and revocation after a green check',async t=>{
  const {check,sign,view,archive,proposal,links}=archiveProject(t);
  check(1);
  await sign(view().revision);
  check(0,...gate);
  const old=fs.readFileSync(proposal,'utf8');
  const before=fs.readFileSync(links,'utf8');
  assert.equal(archive().blocked,false);
  const complete=JSON.parse(fs.readFileSync(proposal));
  fs.writeFileSync(proposal,old);
  assert.match(check(2,'--archive-base','HEAD').error,/Unapproved baseline/);
  fs.writeFileSync(proposal,JSON.stringify({...complete,title:'Rewritten after approval'}));
  assert.match(check(2,'--archive-base','HEAD').error,/archive decision/);
  fs.writeFileSync(proposal,old);
  fs.writeFileSync(links,before);
  check(0,...gate);
  await sign(view().revision,'request-changes');
  assert.equal(archive().blocked,true);
  assert.equal(fs.readFileSync(links,'utf8'),before);
});

test('a stale draft or overlapping proposal cannot promote the wrong baseline',async t=>{
  const {check,sign,view,archive,links,proposal,root}=archiveProject(t);
  check(1);
  await sign(view().revision);
  check(0,...gate);
  const duplicate=join(root,'.poise/changes/shared.json');
  const draft=JSON.parse(fs.readFileSync(proposal));
  fs.writeFileSync(duplicate,JSON.stringify({...draft,id:'shared'}));
  assert.equal(archive().blocked,true);
  fs.unlinkSync(duplicate);
  const data=JSON.parse(fs.readFileSync(links));
  data.rules.find(r=>r.id==='rounding').anchor.paragraph='sha256:'+'1'.repeat(64);
  fs.writeFileSync(links,JSON.stringify(data));
  assert.throws(archive,/baseline changed/);
});

test('a later signed decision blocks merging an archive prepared before revocation',async t=>{
  const {root,check,view,archive,sign,proposal,links,receipt}=archiveProject(t);
  check(1);
  const revision=view().revision;
  await sign(revision);
  check(0,...gate);
  // Represent a second checkout still reviewing the applied proposal.
  const unarchived=[proposal,links].map(p=>fs.readFileSync(p));
  archive();
  const archived=[proposal,links].map(p=>fs.readFileSync(p));
  const restore=files=>[proposal,links].forEach((p,i)=>fs.writeFileSync(p,files[i]));
  restore(unarchived);
  await sign(revision,'request-changes');
  restore(archived);
  fs.unlinkSync(receipt(2));
  const rerun=check(1,'--archive-base','HEAD');
  assert.equal(rerun.executionPassed,true);
  assert.equal(rerun.decisions[0].approval.status,'history behind');
  assert.equal(reviewsCommand(['sync','price'],root).restored,1);
  assert.equal(check(1,'--archive-base','HEAD').decisions[0].approval.status,'changes requested');
});

test('a later signed request cannot be removed to reinstate approval, even with green execution',async t=>{
  const {root,sign,view,check,ledger,receipt,sync}=protectedReviews(t);
  terminal(t,p=>p.includes('request-changes')?'request-changes price':'approve price');
  check(1,...gate);
  const {revision}=view();
  await sign(revision);
  check(0,...gate);
  const first=view().approval.ledger;
  assert.equal(first.status,'current');
  assert.equal(view().state,'verified');
  await sign(revision,'request-changes');
  assert.equal(view().approval.status,'changes requested');
  assert.equal(view().projectPassed,null);
  const signed=JSON.parse(fs.readFileSync(receipt(2)));
  assert.throws(()=>publishRecord(root,ledger,'trips',first.tip,signed),/advanced/);
  fs.unlinkSync(receipt(2));
  const failed=check(1,...gate);
  assert.equal(failed.executionPassed,true);
  assert.equal(failed.decisions[0].approval.status,'history behind');
  assert.equal(view().approval.ledger.latest,'changes requested');
  await assert.rejects(sign(revision),/not current/);
  fs.unlinkSync(receipt(1));
  assert.equal(view().blocked,true);
  assert.equal(sync().restored,2);
  assert.equal(sync().restored,0);
  assert.equal(view().approval.status,'changes requested');
  await sign(revision);
  assert.equal(view().state,'project check required');
  assert.equal(readLedger(root,ledger,'trips').byId.get('price').length,3);
  check(0,...gate);
  // A sibling receipt with the same reviewer signature cannot be silently replaced.
  const altered=JSON.parse(fs.readFileSync(receipt(3)));
  altered.extra=true;
  fs.writeFileSync(receipt(3),JSON.stringify(altered));
  assert.equal(view().approval.status,'history diverged');
  assert.throws(sync,/overwrite/);
});

test('unavailable, substituted, or malformed Git history fails closed',async t=>{
  const {root,view,policy,check,ledger,sync}=protectedReviews(t);
  check(1);
  policy('peer','author',{...ledger,genesis:'0'.repeat(40)});
  assert.equal(view().approval.status,'history unavailable');
  assert.throws(sync,/genesis/);
  policy('peer','author',ledger);
  assert.throws(()=>reviewsCommand(['init','--remote',ledger.remote],root),/publication/);
  assert.throws(()=>reviewsCommand(['init','--remote',root],root),/outside/);
  const git=(...args)=>execFileSync('git',['--git-dir='+ledger.remote,...args],{encoding:'utf8'}).trim();
  const tree=git('rev-parse',ledger.genesis+'^{tree}');
  const bad=git('-c','user.name=trial','-c','user.email=trial@example.org','commit-tree',tree,'-p',ledger.genesis,'-m','invalid');
  git('update-ref','refs/heads/poise-reviews',bad);
  assert.equal(view().canApprove,false);
  assert.throws(sync,/Invalid review commit/);
  fs.renameSync(ledger.remote,ledger.remote+'-offline');
  assert.equal(check(1,...gate).decisions[0].approval.status,'history unavailable');
});

test('a signed decision clears only its rule, with current evidence and independent reruns',async t=>{
  const {root,sign,check,view,doc,open,run}=project(t);
  const a=check(1);
  assert.equal(a.executionPassed,true);
  const {revision,canApprove}=view();
  assert.ok(canApprove);
  await assert.rejects(sign('old'),/Stale/);
  terminal(t,p=>p.includes('request-changes')?'request-changes price':'approve price');
  await sign(revision);
  assert.equal(view().approval.status,'approved');
  assert.equal(view().blocked,true);
  assert.equal(check(0,...gate).decisions[0].satisfies,true);
  assert.equal(view().state,'verified');
  check(1);
  const text=fs.readFileSync(doc,'utf8');
  fs.writeFileSync(doc,text.split('\n\n').reverse().join('\n\n')+'\n');
  assert.equal(view().revision,revision);
  fs.writeFileSync(doc,text);
  const file=join(root,'src/trips.mjs');
  fs.appendFileSync(file,'\n// implementation changed\n');
  assert.equal(view().approval.status,'reopened');
  assert.equal(check(1,...gate).decisions[0].satisfies,false);
  fs.writeFileSync(file,fs.readFileSync(file,'utf8').split('\n// implementation changed')[0]);
  check(0,...gate);
  const proposal=JSON.parse(fs.readFileSync(join(root,'.poise/changes/price.json')));
  proposal.id='parallel';
  proposal.rules[0].after='Another approach.';
  fs.writeFileSync(join(root,'.poise/changes/parallel.json'),JSON.stringify(proposal));
  assert.equal(view().state,'overlap');
  check(1,...gate);
  run('change','close','parallel','--reason','Duplicate');
  await sign(revision,'request-changes');
  assert.equal(view().approval.status,'changes requested');
  check(1,...gate);
  await sign(revision);
  open('separate','own_share','The reader sees a subtotal.');
  run('change','apply','separate');
  // Both rules participate in the same journey, so review the new shared scope.
  assert.equal(check(1,...gate).decisions[0].approval.status,'reopened');
  await sign(view().revision);
  assert.deepEqual(check(1,...gate).review,['trips/own_share']);
  const record=join(root,'.poise/decisions/price/00000002.json');
  fs.writeFileSync(record,fs.readFileSync(record,'utf8').replace('Check the example','All good'));
  assert.throws(view,/signature/);
});

test('enforce reviewer eligibility, revision checks during confirmation, and fresh full runs',async t=>{
  const {policy,sign,view,check,doc}=project(t);
  check(1,'--affected');
  assert.equal(view().canApprove,false);
  check(1);
  policy('peer','pilot');
  const text=fs.readFileSync(doc,'utf8');
  let edit=true;
  terminal(t,()=>{
    if(edit)fs.writeFileSync(doc,text.replace('extra cent','extra fee'));
    return 'approve price';
  });
  await assert.rejects(sign(view().revision),/eligible/);
  policy('self','pilot');
  await assert.rejects(sign(view().revision),/Stale/);
  fs.writeFileSync(doc,text);
  edit=false;
  await sign(view().revision);
  policy('peer','pilot');
  assert.equal(view().approval.status,'ineligible');
  check(1,...gate);
});

test('a failed rerun blocks a still-approved revision until the same test passes again',async t=>{
  const {root,check,view,sign}=project(t);
  const path=join(root,'tests/trips.test.mjs');
  fs.writeFileSync(path,fs.readFileSync(path,'utf8').replace("const shared = splitBill(",
    "if (process.env.POISE_TRIAL_FAILURE==='yes') throw Error('Simulated outage');\n  const shared = splitBill("));
  terminal(t,()=> 'approve price');
  check(1);
  const {revision}=view();
  await sign(revision);
  const old=process.env.POISE_TRIAL_FAILURE;
  try{
    process.env.POISE_TRIAL_FAILURE='yes';
    const failed=check(1,...gate);
    assert.equal(failed.decisions[0].satisfies,false);
    assert.equal(failed.executionPassed,false);
    assert.equal(view().approval.status,'approved');
    assert.equal(view().revision,revision);
    assert.equal(view().blocked,true);
  }finally{
    if(old===undefined)delete process.env.POISE_TRIAL_FAILURE;
    else process.env.POISE_TRIAL_FAILURE=old;
  }
  check(0,...gate);
  assert.equal(view().blocked,false);
});

test('watch emits complete read-only frames and recovers after an interrupted save',{timeout:15000},async t=>{
  const {root,check}=project(t);
  const child=spawn(process.execPath,[cli,'review','price','--watch','--json'],{cwd:root});
  t.after(()=>child.kill());
  const stream=createInterface({input:child.stdout})[Symbol.asyncIterator]();
  let seq=0;
  async function next(event){
    const row=JSON.parse((await stream.next()).value);
    assert.equal(row.schema,1);
    assert.equal(row.seq,++seq);
    assert.equal(row.event,event);
    return row.review;
  }
  assert.equal((await next('review.snapshot')).blocked,true);
  fs.mkdirSync(join(root,'.poise/.local'),{recursive:true});
  const path=join(root,'.poise/.local/last-check.json');
  fs.writeFileSync(path,JSON.stringify({id:'run_1',incomplete:true,pid:process.pid}));
  assert.equal((await next('check.started')).state,'checking');
  fs.writeFileSync(path,JSON.stringify({id:'run_1',incomplete:true}));
  assert.equal(await next('review.unavailable'),null);
  check(1);
  const recovered=await next('review.snapshot');
  if(recovered.state==='checking'){
    // A longer check may still be running at the next polling interval.
    assert.equal(recovered.canApprove,false);
    assert.equal(recovered.blocked,true);
    for(;;){
      const frame=JSON.parse((await stream.next()).value);
      assert.equal(frame.seq,++seq);
      if(frame.event==='check.finished'){
        assert.equal(frame.review.canApprove,true);
        break;
      }
      assert.ok(['journey.started','journey.passed','review.changed'].includes(frame.event));
      if(frame.run.running)assert.equal(frame.review.canApprove,false);
    }
  }else assert.equal(recovered.canApprove,true);
});
