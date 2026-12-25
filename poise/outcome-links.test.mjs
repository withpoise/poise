import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {fileURLToPath} from 'node:url';
import {spawnSync,execFileSync} from 'node:child_process';
import {example,inspect,discoverOutcomes} from './inspect.mjs';
import {parseTargets} from './targets.mjs';
import {directory} from './sources.mjs';
import {reconcileOutcomes} from './outcome-links.mjs';

const cli=fileURLToPath(new URL('./cli.mjs',import.meta.url));
const journey='.poise/journeys/read_history.json';
const spec='e2e/chat.spec.mjs';
function setup(t){
  const root=fs.realpathSync(fs.mkdtempSync(join(tmpdir(),'poise-repair-')));
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  const base=join(example,'chat');
  fs.cpSync(base,root,{recursive:true});
  const read=path=>fs.readFileSync(join(root,path),'utf8');
  const write=(path,data)=>fs.writeFileSync(join(root,path),data);
  const original=read(spec), json=read(journey);
  const run=(...args)=>spawnSync(process.execPath,[cli,'reconcile',...args,'--json'],{cwd:root,encoding:'utf8'});
  return {root,base,read,write,original,json,run,
    compare:(apply=true)=>reconcileOutcomes(root,directory(base),apply)};
}

test('preview, apply, rerun from Git and inverse repair preserve everything except the exact fingerprint values',t=>{
  const {root,base,read,write,original,json,run}=setup(t);
  const git=(...args)=>execFileSync('git',args,{cwd:root});
  git('init','-q');
  git('add','-f','.');
  git('-c','user.name=Test','-c','user.email=test@example.invalid','-c','commit.gpgsign=false','commit','-qm','Baseline');
  const edit=original.replaceAll('divider','boundary')
    .replace("await expect(page.getByText('Dinner at seven'))","const incoming = page.getByText('Dinner at seven');\n    await expect(incoming)");
  write(spec,edit);
  const before=run();
  assert.equal(before.status,1,before.stderr);
  assert.equal(JSON.parse(before.stdout).counts.repairable,3);
  assert.equal(read(journey),json);
  const apply=run('--outcomes','--base','HEAD','--apply');
  assert.equal(apply.status,0,apply.stderr);
  assert.equal(JSON.parse(apply.stdout).counts.repaired,3);
  const fixed=read(journey);
  const mask=s=>s.replaceAll(/sha256:[a-f0-9]+/g,'#');
  assert.equal(mask(fixed),mask(json));
  assert.equal(read(spec),edit);
  assert.ok(inspect([root]).journeys[0].outcomes.every(o=>!o.review));
  const again=run('--apply','--base-dir',base);
  assert.equal(again.status,0,again.stderr);
  assert.equal(JSON.parse(again.stdout).counts.updated,3);
  assert.equal(read(journey),fixed);
  const inverse=setup(t);
  inverse.write(journey,fixed);
  assert.equal(reconcileOutcomes(inverse.root,directory(root),true).counts.repaired,3);
  assert.equal(inverse.read(journey),json);
});

test('layout retains links, changed context needs review even when the expressions are identical',t=>{
  const {write,original,compare,json,read}=setup(t);
  write(spec,original.replace('expect(divider)','\n    expect( /* marker */ divider )'));
  assert.equal(compare().review,0);
  write(spec,original.replace("'separator'","'button'"));
  const changed=compare();
  assert.equal(changed.counts.stable,5);
  assert.match(changed.journeys[0].firstDifference.after,/button/);
  assert.equal(changed.journeys[0].review,'test-changed');
  assert.equal(read(journey),json);
});

test('never auto-repair changes to intent, duplicate expressions, complex helpers, shadowing or partial rewrites',t=>{
  const {write,original,compare,json,read}=setup(t);
  const line='await expect(divider).toHaveCount(0);';
  for(const [text,reason] of [
    [line.replace('(0)','(1)'),'changed-or-missing'],
    [line.replace('(0)','(0, {timeout: 3})'),'changed-or-missing'],
    [line+line,'ambiguous'],
    ['async function done(){await jump.click();'+line+'} await done();','changed-or-missing'],
    ['','changed-or-missing'],
  ]){
    write(spec,original.replace(line,text));
    const r=compare();
    assert.equal(r.review,1);
    const row=r.journeys[0].rows.at(-1);
    assert.equal(row.reason,reason);
    if(text.includes('(1)'))assert.match(row.suggestion.source,/Count\(1\)/);
    assert.equal(read(journey),json);
  }
  for(const text of [
    original.replaceAll('divider','boundary').replace('toHaveCount(0)','toHaveCount(1)'),
    original.replace('expect(divider)','expect(thread)'),
    original.replaceAll('divider','boundary').replace('await jump.click();','{ const boundary = jump; await boundary.click(); }'),
    original.replaceAll('divider','boundary').replace('getByRole(\'separator\')','getByRole(\'button\')'),
    original.replaceAll('divider','boundary').replace(line.replace('divider','boundary'),''),
  ]){
    write(spec,text);
    assert.equal(compare().review,1);
    assert.equal(read(journey),json);
  }
});

test('do not undo manual edits or revive removed mappings',t=>{
  const {write,original,compare,json,read,root}=setup(t);
  write(spec,original.replaceAll('divider','boundary'));
  const altered=json.replace(/sha256:[0-9a-f]{64}/,'sha256:'+'1'.repeat(64));
  write(journey,altered);
  assert.equal(compare().review,1);
  assert.equal(read(journey),altered);
  write(journey,json.replace('divider_visible','other'));
  assert.equal(compare().journeys[0].review,'journey-changed');
  fs.unlinkSync(join(root,journey));
  assert.equal(compare().review,1);
  assert.ok(!fs.existsSync(join(root,journey)));
});

test('reconciliation rejects indirect files, bad flags and a different repo',t=>{
  const {root,base,write,compare,run}=setup(t);
  assert.equal(run('--outcomes','--apply','--oops').status,2);
  const path=join(root,journey);
  fs.unlinkSync(path);
  fs.symlinkSync(join(base,journey),path);
  assert.throws(()=>compare(),/indirect/);
  fs.unlinkSync(path);
  write('.poise/config.json','{"format":1,"repo":"other"}');
  assert.throws(()=>compare(),/identity/);
});

test('repeated static page locators stay local to direct assertions in one block',t=>{
  const {root,original,write,read,json}=setup(t);
  const inline=original.replaceAll("page.getByRole('separator')","page.locator('hr')")
    .replace("    const divider = page.locator('hr');\n",'')
    .replaceAll("expect(divider)","expect(page.locator('hr'))");
  const shared=inline.replaceAll("expect(page.locator('hr'))","expect(rows)")
    .replace("    await expect(rows)", "    const rows = page.locator('hr');\n    await expect(rows)");
  const base=setup(t);
  base.write(spec,inline);
  const newData=JSON.parse(json);
  const expressions=inspect([base.root]).journeys[0].outcomes;
  const candidates=discoverOutcomes(base.root,'read_history').candidates;
  assert.equal(expressions.length,candidates.length);
  newData.steps.flatMap(s=>s.outcomes).forEach((o,i)=>{o.fingerprint=candidates[i].fingerprint;});
  base.write(journey,JSON.stringify(newData));
  write(journey,JSON.stringify(newData));
  const run=()=>reconcileOutcomes(root,directory(base.root),true);
  for(const unsafe of [shared.replace("'hr'","'button'"),shared.replace('await jump.click();','await jump.click(); use(rows);')]){
    write(spec,unsafe);
    assert.equal(run().review,1);
    assert.equal(read(journey),JSON.stringify(newData));
  }
  write(spec,shared);
  assert.equal(run().counts.repaired,2);
  assert.ok(inspect([root]).journeys[0].outcomes.every(o=>!o.review));
});

// Use two calls to the very same matcher. Only argument substitution can
// preserve the original two fingerprints, and only the site distinguishes
// the two observations within each attempt.
function helperFixture(t){
  const prior=setup(t), next=setup(t);
  const inline=prior.original.replace('await expect(divider).toBeVisible();','await expect(divider).toHaveCount(1);');
  prior.write(spec,inline);
  const data=JSON.parse(prior.json);
  data.steps[0].outcomes[0].fingerprint=discoverOutcomes(prior.root,'read_history').candidates[0].fingerprint;
  const json=JSON.stringify(data);
  for(const entry of [prior,next])entry.write(journey,json);
  const code=inline.replace('await expect(divider).toHaveCount(1);',
    'async function count(n) { await expect(divider).toHaveCount(n); }\n    await count(1);')
    .replace('await expect(divider).toHaveCount(0);','await count(0);');
  next.write(spec,code);
  return {...next,code,json,run:()=>reconcileOutcomes(next.root,directory(prior.root),true)};
}

test('local helper extraction preserves the assertion ID and raw file',t=>{
  const {root,original,write,json,read,compare}=setup(t);
  const line='await expect(divider).toHaveCount(0);';
  for(const replacement of [
    'async function done() { '+line+' } await done();',
    'const done = async () => expect(divider).toHaveCount(0); await done();'
  ]){
    write(spec,original.replace(line,replacement));
    const r=compare();
    assert.equal(r.review,0);
    assert.equal(r.counts.stable,5);
    assert.deepEqual(r.files,[]);
    assert.equal(read(journey),json);
    const candidate=discoverOutcomes(root,'read_history').candidates.at(-1);
    assert.equal(candidate.source,'done()');
    assert.equal(candidate.helper.shared,false);
    assert.ok(!inspect([root]).journeys[0].outcomes.at(-1).site);
  }
});

test('both helper calls retain exact inline fingerprints and distinct sites across moves and renames',t=>{
  const {code,run,json,read,write,root}=helperFixture(t);
  for(const variant of [code,'\n'+code.replaceAll('count(', 'checkCount('),
    code.replace('async function count(n)', 'const count = async (n) =>')]){
    write(spec,variant);
    const result=run();
    assert.equal(result.review,0);
    assert.equal(result.counts.stable,5);
    assert.deepEqual(result.files,[]);
    assert.equal(read(journey),json);
    const entries=inspect([root]).journeys[0].outcomes.filter(o=>o.site);
    assert.equal(entries.length,2);
    assert.equal(entries[0].line,entries[1].line);
    assert.notEqual(entries[0].site,entries[1].site);
    assert.notEqual(entries[0].fingerprint,entries[1].fingerprint);
  }
});

test('review reordered, deleted, duplicate, dynamic, escaped and non-equivalent helper calls',t=>{
  const {code,run,json,read,write}=helperFixture(t);
  for(const variant of [
    code.replace('count(1)','count(3)').replace('count(0)','count(1)').replace('count(3)','count(0)'),
    code.replace('await count(0);',''),
    code.replace('count(0)','count(1)'),
    code.replace('count(1)','count(1); await count(1)'),
    code.replace('count(1)','count(value)'),
    code.replace('await count(1);','const alias=count; await alias(1);'),
    code.replace('count(1)','count(1,2)'),
    code.replace('toHaveCount(n)','toHaveCount(n + 1)'),
    code.replace('count(n)','count(n=1)'),
    code.replace('await count(1);','const test = other; await count(1);'),
    code.replace('await count(1);','const expect = other; await count(1);'),
    code.replace('toHaveCount(n)','toHaveCount(expect(n))'),
    code.replace('expect(divider)','expect(thread)'),
    code.replace('await count(1);','if (enabled) await count(1);'),
    code.replace('await count(1);','await Promise.all([count(1)]);'),
    code.replace('await count(1);','const nested=async()=>{const count=other; await count(1);}; await count(1);')
  ]){
    write(spec,variant);
    const r=run();
    assert.equal(r.review,1,variant);
    assert.deepEqual(r.files,[]);
    assert.equal(read(journey),json);
  }
});

test('unary operator changes invalidate both the expectation and the test',()=>{
  const target=expr=>parseTargets('example.ts', "import {test, expect} from '@playwright/test';"+
    "test('check',async()=>{expect(value).toBe("+expr+");});")[0];
  for(const [a,b] of [['-1','+1'],['!value','+value'],['i++','i--']]){
    const before=target(a),after=target(b);
    assert.notEqual(before.fingerprint,after.fingerprint);
    assert.notEqual(before.assertions[0].fingerprint,after.assertions[0].fingerprint);
  }
});
