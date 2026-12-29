import {test} from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {execFileSync,spawnSync} from 'node:child_process';
import {example,inspect} from './inspect.mjs';
import {changeCommand,renderChange} from './changes.mjs';

const doc='docs/trips.md';
const price=['--rule','rounding','--text','The payer covers the cent.'];
const split=['--rule','rounding','--text','The organiser pays it next time.'];
const resolve=['change','resolve','first','second','--as','combined','--title','Combined'];
function project(t){
  const root=fs.realpathSync(fs.mkdtempSync(join(tmpdir(),'poise-changes-')));
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  fs.cpSync(join(example,'journeys'),root,{recursive:true});
  const read=p=>fs.readFileSync(join(root,p),'utf8');
  const write=(p,v)=>fs.writeFileSync(join(root,p),v);
  const run=(cmd,...args)=>changeCommand(cmd,args,{root});
  const open=(id,...args)=>run('change','open',id,'--title','Title '+id,...args);
  const cli=(code,...args)=>{
    const p=spawnSync(process.execPath,[join(import.meta.dirname,'cli.mjs'),...args,'--json'],
      {cwd:root,env:{...process.env,NODE_TEST_CONTEXT:undefined},encoding:'utf8'});
    assert.equal(p.status,code,p.stdout+p.stderr);
    return JSON.parse(p.stdout||p.stderr);
  };
  return {root,read,write,run,open,cli};
}

test('two competing changes preserve their original proposals and carry unrelated rules into a resolution',t=>{
  const {root,read,write,cli,run,open}=project(t);
  const before=inspect([root]),text=read(doc);
  open('first',...price,'--rule','own_share','--text','The reader sees a subtotal.');
  open('second',...split);
  assert.deepEqual(inspect([root]),before);
  const list=cli(1,'changes','--check');
  assert.equal(list.overlaps.length,1);
  assert.equal(list.overlaps[0].rule,'trips/rounding');
  assert.deepEqual(list.changes[0].journeys,['trips/history','trips/share']);
  assert.match(renderChange(list),/Different proposals/);
  assert.throws(()=>run('change','apply','first'),/overlapping/);
  assert.throws(()=>run(...resolve),/Supply/);
  const combined=run(...resolve,...price);
  assert.equal(combined.rules.length,2);
  assert.equal(run('changes','--check').blocked,false);
  assert.equal(run('change','first').supersededBy,'combined');
  assert.equal(run('changes','--all').changes.length,3);
  assert.throws(()=>open('first',...split),/already exists/);
  assert.throws(()=>run('change','apply','second'),/no longer open/);
  assert.deepEqual(run('change','apply','combined','--dry-run').documents,[doc]);
  assert.equal(read(doc),text);
  assert.deepEqual(run('change','apply','combined').reviewRequired,['trips/own_share','trips/rounding']);
  assert.deepEqual(run('change','apply','combined').documents,[]);
  assert.match(read(doc),/payer covers the cent\. <!--p:rounding-->/);
  assert.match(read(doc),/reader sees a subtotal\. <!--p:own_share-->/);
  const file='.poise/changes/first.json';
  write(file,read(file).replace('payer','guest'));
  assert.throws(()=>run('changes'),/changed proposal/);
});

test('same intent, independent rules, closing and mismatched baselines stay distinct',t=>{
  const {open,run,write,read}=project(t);
  open('first',...price);
  open('second',...price);
  open('other','--rule','own_share','--text','Show the total.');
  assert.equal(run('changes','--check').blocked,false);
  assert.equal(run('changes').overlaps[0].divergent,false);
  assert.throws(()=>run('change','resolve','first','other','--as','x','--title','X'),/No shared/);
  const path='.poise/changes/second.json';
  write(path,read(path).replace('hotel bill','meal'));
  assert.throws(()=>run(...resolve,...price),/Different baselines/);
  assert.equal(run('changes','--check').blocked,true);
  run('change','close','second','--reason','Withdrawn');
  assert.equal(run('changes','--check').blocked,false);
  assert.equal(run('change','second').closed,'Withdrawn');
  assert.throws(()=>run('change','apply','second'),/no longer open/);
  assert.equal(run('changes').changes.length,2);
});

test('current passes cannot certify a proposal and rerunning after apply keeps wording review',t=>{
  const {cli,run,open}=project(t);
  cli(0,'check','--save');
  open('first',...price);
  const pending=cli(1,'review','first','--last');
  assert.equal(pending.evidence,'proposal untested');
  assert.equal(pending.projectPassed,true);
  assert.equal(pending.journeys[0].status,'passed');
  assert.equal(pending.screens[0].name,'Bill details');
  assert.deepEqual(pending.implementation,['src/trips.mjs']);
  run('change','apply','first');
  const stale=run('change','first','--last');
  assert.equal(stale.rules[0].current.checks[0].status,'stale');
  assert.equal(stale.journeys[0].status,'stale');
  assert.notEqual(stale.revision,pending.revision);
  const changed=cli(1,'check','--save');
  assert.ok(changed.runs.every(r=>r.passed));
  const result=cli(1,'review','first','--last');
  assert.equal(result.state,'review required');
  assert.equal(result.evidence,'passed');
  assert.equal(result.projectPassed,false);
  assert.equal(result.reviewRequired,true);
});

test('capture edits from a real Git baseline and refuse to overwrite drift',t=>{
  const {root,read,write,open,run}=project(t);
  const git=(...args)=>execFileSync('git',args,{cwd:root,encoding:'utf8'}).trim();
  git('init','--quiet');
  git('add','.');
  git('-c','user.name=Example','-c','user.email=example@example.invalid','-c','commit.gpgSign=false','commit','-qm','Initial fixture');
  const before=read(doc);
  write(doc,before.replace('organiser','payer'));
  assert.throws(()=>open('bad',...price),/Unreviewed baseline/);
  const result=open('first','--base','HEAD');
  assert.equal(result.base,git('rev-parse','HEAD'));
  assert.equal(result.rules.length,1);
  assert.equal(run('change','first').rules[0].state,'applied');
  const drift=before.replace('organiser','guest');
  write(doc,drift);
  assert.equal(run('changes','--check').blocked,true);
  assert.throws(()=>run('change','apply','first'),/drifted/);
  assert.equal(read(doc),drift);
});

test('a resolution can replace an applied parent only by explicit ID and exact text',t=>{
  const {run,open,read,write}=project(t);
  open('first',...price);
  run('change','apply','first');
  const applied=read(doc);
  write(doc,applied.replace('The payer covers the cent.', 'If a hotel bill leaves one cent after an equal split, the trip organiser covers it.'));
  open('second',...split);
  write(doc,applied);
  run(...resolve,'--rule','rounding','--text','Round down.');
  assert.throws(()=>run('change','apply','combined'),/drifted/);
  assert.throws(()=>run('change','apply','combined','--from','second'),/drifted/);
  write(doc,applied.replace('payer','guest'));
  assert.throws(()=>run('change','apply','combined','--from','first'),/drifted/);
  write(doc,applied);
  const result=run('change','apply','combined','--from','first');
  assert.equal(result.rules[0].before,price[3]);
  assert.match(read(doc),/Round down\. <!--p:rounding-->/);
});

test('invalid inputs never write a proposal or follow a redirected changes folder',t=>{
  const {root,open,run}=project(t);
  for(const args of [['../oops',...price],['apply',...price],['x',...price,...price],['x','--rule','unknown','--text','A'],
    ['x','--rule','rounding','--text','New\n\nOther'],['x','--rule','rounding','--text','New <!--p:guest-->']])
    assert.throws(()=>open(...args));
  assert.throws(()=>run('changes','--last','--run','x'));
  assert.throws(()=>run('change','open','x','--title','X','--rule','rounding'));
  fs.symlinkSync(join(root,'docs'),join(root,'.poise/changes'));
  assert.throws(()=>open('first',...price),/ordinary directory/);
  assert.equal(fs.existsSync(join(root,'docs/first.json')),false);
});
