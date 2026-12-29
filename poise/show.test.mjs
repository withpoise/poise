import {test} from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {spawnSync} from 'node:child_process';
import {fileURLToPath} from 'node:url';
import {example} from './inspect.mjs';
import {showDocument,renderDocument} from './show.mjs';

function fixture(t,kind='journeys'){
  const root=fs.mkdtempSync(join(tmpdir(),'poise-show-'));
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  fs.cpSync(join(example,kind),root,{recursive:true});
  const show=(...args)=>showDocument(args,{root});
  const run=(status,...args)=>{
    const p=spawnSync(process.execPath,[fileURLToPath(new URL('./cli.mjs',import.meta.url)),'show',...args],
      {cwd:root,encoding:'utf8',env:{...process.env,NODE_TEST_CONTEXT:undefined}});
    assert.equal(p.status,status,p.stderr+p.stdout);
    return p.stdout||p.stderr;
  };
  return {root,show,run};
}

test('show discovers registered documents and preserves context in source order without executing the project',t=>{
  const {root,run}=fixture(t);
  fs.appendFileSync(join(root,'tests/trips.test.mjs'),'\nthrow Error("must never execute");\n');
  const doc=join(root,'docs/trips.md');
  fs.appendFileSync(doc,'\nUnlinked note.\n\n```\n<!--p:literal-->\n```\n');
  assert.deepEqual(JSON.parse(run(0,'--json')).documents,[{path:'docs/trips.md',rules:2}]);
  const result=run(0,'docs/trips.md');
  assert.match(result,/# Shared expenses[\s\S]*▸ rounding[\s\S]*# Group chat[\s\S]*▸ own_share[\s\S]*Unlinked note/);
  assert.match(result,/<!--p:literal-->/);
  assert.doesNotMatch(result,/<!--p:rounding-->|tests\/trips|passed/);
  const expanded=run(0,'docs/trips.md','--expand');
  assert.match(expanded,/splitBill · src\/trips.mjs:1/);
  assert.match(expanded,/Maya checks|Check a previous bill/);
});

test('agent can focus by rule and see each linked step and platform without unrelated prose',t=>{
  const {run}=fixture(t);
  const data=JSON.parse(run(0,'--rule','own_share','--json'));
  assert.equal(data.rules.length,1);
  assert.doesNotMatch(data.text,/cent/);
  const [rule]=data.rules;
  assert.equal(rule.line,7);
  assert.deepEqual(rule.steps.map(s=>s.position),[1,2]);
  assert.deepEqual(rule.steps[1].screens.map(s=>s.platform),['web','ios','ios']);
  assert.equal(rule.checks[0].result,null);
  assert.equal(rule.steps[0].journeyResult,null);
  const md=run(0,'--rule','own_share','--markdown');
  assert.match(md,/\[openBill\]\(src\/trips.mjs#L9\)/);
  assert.match(md,/Step 2 · Leo opens/);
  assert.doesNotMatch(md,/rounding|passed/);
});

test('hash-linked ADR includes its background reference and the full scenario',t=>{
  const {show}=fixture(t,'hotel');
  const view=show('docs/adr-001.md');
  assert.equal(view.rules[0].references[0].path,'docs/background.md');
  assert.match(renderDocument(view,{markdown:true}),/Context · .*docs\/background.md[\s\S]*Maya paid/);
  assert.equal(show('docs/background.md').rules.length,0);
  assert.throws(()=>show('docs/background.md','--rule','rounding'),/belongs to/);
});

test('saved results are separate per test and journey, clips stay local, stale reports lose verdicts',t=>{
  const {root,show}=fixture(t);
  const report={snapshots:show('docs/trips.md').snapshots,
    runs:[{key:'trips/reader',passed:true},{key:'trips/share',passed:false,detail:'No confirmation on screen'}],
    clips:{'trips/share':'clip.webm'}};
  const save=()=>fs.writeFileSync(join(root,'run.json'),JSON.stringify(report));
  const read=()=>show('--rule','own_share','--run','run.json');
  fs.writeFileSync(join(root,'clip.webm'),'dummy');
  save();
  const [rule]=read().rules;
  assert.equal(rule.checks[0].result,'passed');
  assert.equal(rule.steps[1].journeyResult,'failed');
  assert.equal(rule.steps[1].journeyFailure,'No confirmation on screen');
  assert.equal(rule.checks[0].failure,null);
  assert.match(renderDocument(read()),/Journey failure · No confirmation on screen/);
  assert.equal(rule.steps[1].recording,'clip.webm');
  assert.equal(rule.steps[0].journeyResult,null);
  fs.unlinkSync(join(root,'clip.webm'));
  assert.equal(read().rules[0].steps[1].recording,null);
  report.runs.push(report.runs[0]);save();
  assert.throws(read,/duplicate/);
  report.runs.pop();save();
  const file=join(root,'docs/trips.md');
  fs.writeFileSync(file,fs.readFileSync(file,'utf8').replace('their own','another').replaceAll('\n','\r\n'));
  const stale=read();
  assert.equal(stale.evidence,'stale');
  assert.equal(stale.rules[0].steps[1].journeyFailure,null);
  assert.ok(stale.rules[0].review);
  assert.match(renderDocument(stale),/Review required/);
  assert.doesNotMatch(renderDocument(stale),/passed|failed|Watch journey/);
});

test('unknown files, invalid options and unknown rule IDs give actionable errors',t=>{
  const {run,show}=fixture(t);
  assert.throws(()=>show('../secrets.md'),/Unknown document/);
  assert.throws(()=>show('--rule','nonsense'),/Unknown rule/);
  assert.throws(()=>show('--rule'),/poise show/);
  assert.match(JSON.parse(run(2,'docs/trips.md','--markdown','--json')).error,/poise show/);
});

test('saved evidence follows the installed check through regression, stale inputs and repair',t=>{
  const {root,run}=fixture(t,'anchors');
  const cli=fileURLToPath(new URL('./cli.mjs',import.meta.url));
  const check=(exit,...args)=>{
    const p=spawnSync(process.execPath,[cli,'check',root,'--save','--json',...args],
      {encoding:'utf8',env:{...process.env,NODE_TEST_CONTEXT:undefined}});
    assert.equal(p.status,exit,p.stderr+p.stdout);
    return JSON.parse(p.stdout||p.stderr);
  };
  const last=['--rule','a7f3','--last'];
  assert.match(run(2,...last),/check --save/);
  assert.match(run(2,...last,'--run','anything.json'),/Usage|poise show/);
  assert.equal(check(0).passed,true);
  const local=join(root,'.poise/.local');
  assert.equal(fs.readFileSync(join(local,'.gitignore'),'utf8'),"*\n");
  assert.equal(fs.statSync(join(local,'last-check.json')).mode&0o077,0);
  assert.match(run(0,...last),/Test · passed/);
  const file=join(root,'src/hotel.mts');
  const original=fs.readFileSync(file,'utf8');
  fs.writeFileSync(file,original.replace('guest === organiser','guest === payer'));
  assert.match(run(0,...last),/Results and recordings hidden/);
  assert.equal(check(1).passed,false);
  const failed=JSON.parse(run(0,...last,'--json'));
  assert.equal(failed.overall,false);
  assert.match(failed.rules[0].checks[0].failure,/Expected Leo.*Maya owes €3.34/);
  assert.match(run(0,...last,'--markdown'),/Test failure · Expected Leo/);
  fs.writeFileSync(file,original);
  assert.doesNotMatch(run(0,...last),/Expected Leo|blocked|passed/);
  assert.equal(check(0).passed,true);
  assert.match(run(0,...last),/Saved project check · passed/);
  fs.writeFileSync(file,'// missing symbol');
  check(2);
  fs.writeFileSync(file,original);
  assert.match(run(2,...last),/did not finish/);
});

test('a saved check follows the marked paragraph, grouping and split link files without rerunning',t=>{
  const {root,show}=fixture(t);
  const read=p=>fs.readFileSync(join(root,p),'utf8');
  const write=(p,v)=>fs.writeFileSync(join(root,p),typeof v==='string'?v:JSON.stringify(v));
  const cli=fileURLToPath(new URL('./cli.mjs',import.meta.url));
  const checked=spawnSync(process.execPath,[cli,'check','--save','--json'],
    {cwd:root,encoding:'utf8',env:{...process.env,NODE_TEST_CONTEXT:undefined}});
  assert.equal(checked.status,0,checked.stderr+checked.stdout);
  const report=JSON.parse(checked.stdout);
  const last=()=>show('--rule','own_share','--last');
  assert.equal(last().evidenceMatch,'exact');
  const {evidenceKey,evidenceKeys,...legacy}=report;
  assert.equal(evidenceKeys.version,1);
  assert.match(evidenceKey,/^v1:sha256:/);
  write('old.json',legacy);
  const old=()=>show('--rule','own_share','--run','old.json');
  assert.equal(old().evidenceMatch,'exact');
  const [before,rule]=read('docs/trips.md').split('# Group chat');
  write('docs/trips.md',before);
  write('docs/bills.md','# Bills'+rule);
  const path='.poise/links/trips.json',links=JSON.parse(read(path));
  links.documents.push({id:'bills',path:'docs/bills.md'});
  links.features=[{id:'billing',name:'Bills',rules:['own_share','rounding']}];
  write(path,links);
  assert.equal(old().evidence,'stale');
  assert.equal(last().evidenceMatch,'equivalent');
  const {rules,checks,implements:bindings,...rest}=links;
  write(path,rest);
  write('.poise/links/more.json',{checks:checks.reverse(),implements:bindings.reverse(),rules:rules.reverse()});
  const moved=last();
  assert.equal(moved.evidenceMatch,'equivalent');
  assert.notDeepEqual(moved.snapshots,report.snapshots);
  assert.equal(moved.path,'docs/bills.md');
  assert.equal(moved.rules[0].checks[0].result,'passed');
  assert.equal(moved.rules[0].features[0].name,'Bills');
  assert.ok(moved.rules[0].steps.every(step=>step.journeyResult==='passed'));
  assert.match(renderDocument(moved),/Using saved evidence/);
  for(const file of ['tests/trips.test.mjs','src/trips.mjs']){
    const text=read(file);
    write(file,text+'\n// changed');
    assert.equal(last().evidence,'stale');
    write(file,text);
  }
  write('docs/bills.md',rule.replace('their own','the largest'));
  assert.equal(last().evidence,'stale');
  assert.ok(last().rules[0].review);
  write('docs/bills.md',rule);
  write('.poise/links/more.json',{checks,implements:bindings.slice(1),rules});
  assert.equal(last().evidence,'stale');
});

test('a saved run can be partially reused after a rule edit, but a fresh green suite still needs review',t=>{
  const {root,show}=fixture(t);
  const check=(exit,...args)=>{
    const p=spawnSync(process.execPath,[join(import.meta.dirname,'cli.mjs'),'check','--json',...args],
      {cwd:root,encoding:'utf8',env:{...process.env,NODE_TEST_CONTEXT:undefined}});
    assert.equal(p.status,exit,p.stderr+p.stdout);
    return JSON.parse(p.stdout);
  };
  check(0,'--save');
  const last=()=>show('docs/trips.md','--last');
  const path=join(root,'docs/trips.md'),original=fs.readFileSync(path,'utf8');
  fs.writeFileSync(path,original.replace('organiser','payer'));
  const {rules,evidence,overall}=last();
  assert.equal(evidence,'partial');
  assert.equal(overall,null);
  assert.equal(rules[0].checks[0].stale,true);
  assert.equal(rules[0].checks[0].result,null);
  assert.equal(rules[1].checks[0].result,'passed');
  assert.deepEqual(rules[1].steps.map(s=>s.journeyResult),['passed',null]);
  const rerun=check(1);
  assert.deepEqual(rerun.review,['trips/rounding']);
  assert.ok(rerun.runs.every(r=>r.passed));
  assert.equal(last().evidence,'partial');
  fs.writeFileSync(path,original);
  assert.equal(last().overall,true);
  assert.equal(last().evidenceMatch,'exact');
});

test('a saved check refuses redirected cache directories and never changes other workspaces',t=>{
  const {root}=fixture(t);
  const outside=fs.mkdtempSync(join(tmpdir(),'poise-outside-'));
  t.after(()=>fs.rmSync(outside,{recursive:true,force:true}));
  fs.symlinkSync(outside,join(root,'.poise/.local'));
  const cli=fileURLToPath(new URL('./cli.mjs',import.meta.url));
  const p=spawnSync(process.execPath,[cli,'check','--save'],{cwd:root,encoding:'utf8'});
  assert.equal(p.status,2);
  assert.match(p.stderr,/ordinary directory/);
  assert.deepEqual(fs.readdirSync(outside),[]);
});

test('an unrelated passing rule cannot hide a failed journey or misdirect the hint',t=>{
  const {root,run}=fixture(t);
  const file=join(root,'tests/trips.test.mjs');
  fs.writeFileSync(file,fs.readFileSync(file,'utf8').replace("openBill(previous,'Maya'),333","openBill(previous,'Maya'),999"));
  const cli=fileURLToPath(new URL('./cli.mjs',import.meta.url));
  const result=spawnSync(process.execPath,[cli,'check','--save'],{cwd:root,encoding:'utf8',
    env:{...process.env,NODE_TEST_CONTEXT:undefined}});
  assert.equal(result.status,1);
  assert.match(result.stdout,/2\/2 rule checks passed[\s\S]*1\/2 journeys passed[\s\S]*show --rule own_share --last/);
  const view=JSON.parse(run(0,'--rule','own_share','--last','--json'));
  assert.equal(view.overall,false);
  assert.equal(view.rules[0].checks[0].result,'passed');
  assert.match(view.rules[0].steps[0].journeyFailure,/999/);
  assert.equal(view.rules[0].steps[1].journeyFailure,null);
  assert.doesNotMatch(run(0,'--rule','rounding','--last'),/Journey failure/);
});
