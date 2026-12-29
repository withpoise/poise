import {test} from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {spawnSync} from 'node:child_process';
import {example,inspect} from './inspect.mjs';
import {affectedPlan} from './reference-plan.mjs';
import {beginRun,lastRun} from './project.mjs';

function fixture(t){
  const root=fs.mkdtempSync(join(tmpdir(),'poise-affected-'));
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  fs.cpSync(join(example,'journeys'),root,{recursive:true});
  const read=p=>fs.readFileSync(join(root,p),'utf8');
  const write=(p,s)=>fs.writeFileSync(join(root,p),s);
  const tests='tests/trips.test.mjs';
  write(tests,"import fs from 'node:fs';\n"+read(tests).replaceAll('() => {',`ctx => {
    fs.appendFileSync('executed',ctx.name+'\\n');
    if(ctx.name==='organiser covers the cent' && fs.existsSync('fail'))throw Error('failed cent');
  `));
  const cli=(status,...args)=>{
    const p=spawnSync(process.execPath,[join(import.meta.dirname,'cli.mjs'),...args,'--json'],
      {cwd:root,encoding:'utf8',env:{...process.env,NODE_TEST_CONTEXT:undefined}});
    assert.equal(p.status,status,p.stderr+p.stdout);
    return JSON.parse(p.stdout||p.stderr);
  };
  const check=(status,...args)=>cli(status,'check','--affected',...args);
  const executed=()=>read('executed').trim().split('\n').filter(Boolean).sort();
  return {root,read,write,cli,check,executed};
}

test('only affected tests execute, with review and the original evidence source preserved',t=>{
  const {root,read,write,cli,check,executed}=fixture(t);
  const cold=check(0,'--dry-run');
  assert.equal(cold.selection.run.length,4);
  assert.ok(!fs.existsSync(join(root,'.poise/.local')));
  assert.ok(!fs.existsSync(join(root,'executed')));
  const baseline=check(0,'--save');
  assert.deepEqual(baseline.selection,cold.selection);
  assert.equal(executed().length,4);
  const prior=read(lastRun);
  write('executed','');
  assert.deepEqual(check(0).selection.run,[]);
  const doc='docs/trips.md';
  write(doc,read(doc).replace('organiser','payer'));
  const preview=check(0,'--dry-run');
  assert.equal(preview.engine,'go');
  const expected=affectedPlan(inspect([root]),JSON.parse(prior));
  assert.deepEqual(preview.selection,expected.selection);
  assert.deepEqual(preview.selection,{run:['trips/extra_cent','trips/share'],reuse:['trips/reader','trips/history']});
  assert.equal(preview.passed,undefined);
  assert.deepEqual(executed(),[]);
  assert.equal(read(lastRun),prior);
  const result=check(1,'--save');
  assert.equal(result.engine,'go');
  assert.deepEqual(result.selection,preview.selection);
  assert.deepEqual(executed(),['Leo opens the bill Maya shared','organiser covers the cent']);
  assert.equal(result.runs.length,4);
  assert.equal(result.verifier.verdicts.execution,'passed');
  assert.deepEqual(result.review,['trips/rounding']);
  assert.equal(result.passed,false);
  assert.equal(result.runs.find(r=>r.key==='trips/share').reusedFrom,undefined);
  const original=JSON.parse(prior).id;
  assert.equal(cli(0,'show','--rule','own_share','--last').rules[0].checks[0].reusedFrom,original);
  write('executed','');
  const pending=JSON.parse(read(lastRun));
  const again=check(1,'--save');
  assert.deepEqual(again.selection,affectedPlan(inspect([root]),pending).selection);
  assert.equal(again.selection.reuse.length,4);
  assert.equal(again.runs.find(r=>r.key==='trips/reader').reusedFrom,original);
  assert.deepEqual(executed(),[]);
  assert.equal(cli(1,'check').selection,undefined);
  assert.equal(executed().length,4);
});

test('moving an inline rule and splitting declarations preserves evidence until the text changes',t=>{
  const {root,read,write,check,executed}=fixture(t);
  check(0,'--save');
  const baseline=JSON.parse(read(lastRun));
  write('executed','');
  const path='.poise/links/trips.json',links=JSON.parse(read(path));
  const rule=links.rules.find(r=>r.id==='rounding');
  links.rules=links.rules.filter(r=>r!==rule);
  write(path,JSON.stringify(links));
  write('.poise/links/rounding.json',JSON.stringify({rules:[rule],
    documents:[{id:'costs',path:'docs/costs.md'}]}));
  const previous=read('docs/trips.md');
  const paragraph=previous.split('\n').find(line=>line.includes('<!--p:rounding-->'));
  write('docs/trips.md',previous.replace(paragraph,''));
  write('docs/costs.md','# Costs\n\n'+paragraph+'\n');
  const moved=check(0);
  assert.deepEqual(moved.selection,affectedPlan(inspect([root]),baseline).selection);
  assert.deepEqual(moved.selection.run,[]);
  assert.deepEqual(executed(),[]);
  write('docs/costs.md',read('docs/costs.md').replace('organiser','payer'));
  const edited=check(1);
  assert.deepEqual(edited.selection,affectedPlan(inspect([root]),baseline).selection);
  assert.deepEqual(edited.selection.run,['trips/extra_cent','trips/share']);
  assert.deepEqual(edited.review,['trips/rounding']);
});

test('failed attempts are retried and an incomplete, damaged or older cache falls back to full execution',t=>{
  const {root,read,write,check,executed}=fixture(t);
  write('fail','yes');
  check(1,'--save');
  write('executed','');
  const failed=check(1);
  assert.deepEqual(failed.selection,affectedPlan(inspect([root]),JSON.parse(read(lastRun))).selection);
  assert.deepEqual(failed.selection.run,['trips/extra_cent']);
  assert.equal(failed.passed,false);
  assert.deepEqual(executed(),['organiser covers the cent']);
  const saved=JSON.parse(read(lastRun));
  for(const entry of ['{',JSON.stringify({...saved,incomplete:true}),JSON.stringify({...saved,evidenceKeys:undefined}),
    JSON.stringify({...saved,nativeDigest:undefined}),JSON.stringify({...saved,nativeAdapter:'other'})]){
    write(lastRun,entry);
    assert.equal(check(0,'--dry-run').selection.run.length,4);
  }
  assert.equal(check(1,'--save').selection.run.length,4);
  check(2,'--dry-run','--save');
  check(2,'.','.');
});

test('a shared selector runs for every consumer when one result needs refreshing',t=>{
  const {root,read,write,check}=fixture(t);
  const file='.poise/links/trips.json',links=JSON.parse(read(file));
  links.checks[1].test=links.checks[0].test;
  write(file,JSON.stringify(links));
  check(0,'--save');
  const saved=JSON.parse(read(lastRun)),graph=inspect([root]);
  saved.runs=saved.runs.filter(row=>row.key!=='trips/reader');
  assert.deepEqual(affectedPlan(graph,saved).selection.run,['trips/extra_cent','trips/reader']);
});

test('only a complete successful journey with the right observation counts is reusable',t=>{
  const graph=inspect([join(example,'chat')]);
  const {snapshots,evidenceKey,evidenceKeys}=graph;
  const journey=graph.journeys[0];
  const runs=[...graph.checks,journey].map(item=>({key:item.key,name:item.test.name,passed:true}));
  const row=runs.at(-1);
  const saved={id:'run_abcd',snapshots,evidenceKey,evidenceKeys,runs};
  const plan=()=>affectedPlan(graph,saved).selection.run;
  assert.deepEqual(plan(),[journey.key]);
  row.outcomes=journey.outcomes.map(o=>({id:o.id,status:'passed',observed:o.occurrences}));
  assert.deepEqual(plan(),[]);
  row.outcomes[0].status='incomplete';
  assert.deepEqual(plan(),[journey.key]);
  row.outcomes[0].status='passed';
  row.outcomes[0].observed--;
  assert.deepEqual(plan(),[journey.key]);
  row.outcomes[0].observed++;
  row.outcomes[0]=row.outcomes[1];
  assert.deepEqual(plan(),[journey.key]);
});

test('a later runner cleanup cannot replace a reused recording with a different video',t=>{
  const {root,read,write,check,cli}=fixture(t);
  check(0,'--save');
  const result=JSON.parse(read(lastRun));
  write('browser.webm','first attempt');
  result.clips={'trips/history':join(root,'browser.webm')};
  beginRun(root)(result);
  const saved=JSON.parse(read(lastRun));
  const file=saved.clips['trips/history'];
  assert.notEqual(file,join(root,'browser.webm'));
  write('browser.webm','different attempt');
  write('docs/trips.md',read('docs/trips.md').replace('organiser','payer'));
  const updated=check(1,'--save');
  assert.equal(updated.clips['trips/history'],file);
  assert.equal(fs.readFileSync(file,'utf8'),'first attempt');
  const view=cli(0,'show','--rule','own_share','--last');
  const [history,share]=view.rules[0].steps;
  assert.equal(history.reusedFrom,saved.id);
  assert.equal(share.reusedFrom,undefined);
  assert.equal(read(history.recording),'first attempt');
});
