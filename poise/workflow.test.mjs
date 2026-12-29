import {test} from 'node:test';
import assert from 'node:assert/strict';
import {generateKeyPairSync} from 'node:crypto';
import {execFileSync,spawnSync} from 'node:child_process';
import fs from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {Interface} from 'node:readline/promises';
import {accept} from './workflow.mjs';

function project(t){
  const dir=fs.realpathSync(fs.mkdtempSync(join(tmpdir(),'poise-everyday-')));
  const root=join(dir,'trip'),key=join(dir,'key'),policy=join(dir,'policy');
  const vars=['POISE_REVIEW_POLICY','POISE_REVIEW_KEY','POISE_INTEGRATION'];
  const original=vars.map(k=>process.env[k]);
  for(const name of vars)delete process.env[name];
  fs.mkdirSync(root);
  t.after(()=>{
    vars.forEach((k,i)=>{if(original[i]===undefined)delete process.env[k];else process.env[k]=original[i];});
    fs.rmSync(dir,{recursive:true,force:true});
  });
  const cli=(code,...args)=>{
    const p=spawnSync(process.execPath,[join(import.meta.dirname,'cli.mjs'),...args,'--json'],
      {cwd:root,env:{...process.env,NODE_TEST_CONTEXT:undefined},encoding:'utf8'});
    assert.equal(p.status,code,p.stderr+p.stdout.slice(0,320));
    return JSON.parse(code===2?p.stderr:p.stdout);
  };
  const git=(...args)=>execFileSync('git',['-c','user.name=Test','-c','user.email=test@example.org',...args],{cwd:root,encoding:'utf8'}).trim();
  const read=p=>fs.readFileSync(join(root,p),'utf8');
  const write=(p,v)=>fs.writeFileSync(join(root,p),v);
  const {repo}=cli(0,'init','--example','journeys');
  git('init','-q');
  git('add','.');
  git('commit','-qm','Initial behaviour');
  const {publicKey,privateKey}=generateKeyPairSync('ed25519');
  fs.writeFileSync(key,privateKey.export({format:'pem',type:'pkcs8'}),{mode:0o600});
  fs.writeFileSync(policy,JSON.stringify({repo,version:1,mode:'self',reviewers:{
    fixture:publicKey.export({format:'pem',type:'spki'})}}));
  process.env.POISE_REVIEW_KEY=key;
  process.env.POISE_REVIEW_POLICY=policy;
  return {dir,root,cli,read,write,git};
}

function terminal(t){
  for(const stream of [process.stdin,process.stderr]){
    const descriptor=Object.getOwnPropertyDescriptor(stream,'isTTY');
    Object.defineProperty(stream,'isTTY',{configurable:true,value:true});
    t.after(()=>{if(descriptor)Object.defineProperty(stream,'isTTY',descriptor);else delete stream.isTTY;});
  }
  t.mock.method(Interface.prototype,'question',async()=> 'approve hotel-rounding');
}
const edit=['change','Hotel rounding','--rule','rounding','--text','The trip organiser pays the extra cent.'];

test('everyday flow preserves signed review and distinguishes local preparation from the target',async t=>{
  const {root,cli,read,git}=project(t);
  const base=git('rev-parse','HEAD');
  assert.equal(cli(0,'show').counts.journeys,2);
  assert.equal(cli(0,'show','trips').rules.length,2);
  const proposal=cli(0,...edit);
  assert.equal(proposal.id,'hotel-rounding');
  assert.match(read('docs/trips.md'),/trip organiser pays/);
  const run=cli(1,'check');
  assert.equal(run.executionPassed,true);
  assert.equal(run.passed,false);
  const review=cli(1,'review');
  assert.equal(review.id,proposal.id);
  assert.ok(review.canApprove);
  assert.match(cli(2,'approve').error,/interactive/);
  terminal(t);
  const accepted=await accept([],root);
  assert.equal(accepted.state,'pending merge');
  assert.equal(accepted.revision,review.revision);
  assert.equal(git('rev-parse','HEAD'),base);
  const checkRef=ref=>cli(0,'review',proposal.id,'--merged-in',ref).integration.state;
  assert.equal(checkRef(base),'pending merge');
  cli(0,'check','--archive-base',base,'--full');
  git('add','.poise','docs');
  git('commit','-qm','Simulated protected integration');
  assert.equal(checkRef('HEAD'),'present in target');
  assert.equal(cli(0,'changes').changes.length,0);
});

test('title can capture an actual edit against Git; ambiguity and overlap never auto-approve',t=>{
  const {cli,read,write}=project(t);
  const file='docs/trips.md';
  write(file,read(file).replace('covers it','pays it'));
  const change=cli(0,'change','Hotel rounding');
  assert.equal(change.rules[0].state,'applied');
  const before=read(file);
  const second=cli(1,'change','Other proposal','--base','HEAD','--rule','rounding','--text','The guest pays.');
  assert.equal(second.state,'overlap');
  assert.equal(read(file),before);
  assert.match(cli(2,'review').error,/Choose a change ID/);
  assert.match(cli(2,'approve','hotel-rounding').error,/overlap/);
  assert.equal(cli(1,'changes','--check').blocked,true);
});

test('an edit after the review prevents acceptance; failing recheck cannot promote the baseline',async t=>{
  const {root,cli,read,write}=project(t);
  const tests='tests/trips.test.mjs',links='.poise/links/trips.json';
  const original=read(links);
  cli(0,...edit);
  cli(1,'check','--full');
  const reviewed=cli(1,'review');
  write(tests,read(tests)+'\nif (process.env.POISE_FIXTURE_FAIL) throw Error("intentional");\n');
  assert.equal(cli(1,'review').canApprove,false);
  assert.notEqual(cli(1,'review').revision,reviewed.revision);
  cli(1,'check');
  terminal(t);
  process.env.POISE_FIXTURE_FAIL='1';
  try{
    const result=await accept([],root);
    assert.equal(result.blocked,true);
    assert.equal(read(links),original);
    assert.equal(cli(0,'changes').changes.length,1);
  } finally {delete process.env.POISE_FIXTURE_FAIL;}
  const resumed=await accept([],root);
  assert.equal(resumed.state,'pending merge');
  assert.equal(cli(0,'review','hotel-rounding').approval.count,1);
});

test('integration receives a verified candidate without signing credentials and cannot assert a merge',async t=>{
  const {root,dir,cli,read}=project(t);
  const hook=join(dir,'submit');
  fs.writeFileSync(hook,'#!/bin/sh\n[ -z "$POISE_REVIEW_KEY$POISE_REVIEW_POLICY" ] || exit 2\ncat > delivery.json\n',{mode:0o700});
  process.env.POISE_INTEGRATION=hook;
  cli(0,...edit);
  cli(1,'check');
  terminal(t);
  const result=await accept([],root);
  const delivery=JSON.parse(read('delivery.json'));
  assert.equal(result.state,'submitted for integration');
  assert.equal(delivery.decision,result.decision);
  assert.equal(delivery.id,'hotel-rounding');
  assert.ok(delivery.files.length>0);
  assert.equal(cli(0,'review',delivery.id,'--merged-in','HEAD').integration.state,'pending merge');
});
