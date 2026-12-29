import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {spawnSync} from 'node:child_process';
import {example,inspect} from './inspect.mjs';
import {readBatch} from './playwright-adapter.mjs';
import {finishCoverage} from './coverage.mjs';
import {viteCoverage} from './recipes/vite-coverage.mjs';
import {lastRun} from './project.mjs';
import {showDocument} from './show.mjs';
import {coverageReport,renderCoverage} from './coverage-report.mjs';

function project(t){
  const root=fs.realpathSync(fs.mkdtempSync(join(tmpdir(),'poise-runtime-')));
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  fs.cpSync(join(example,'journeys'),root,{recursive:true});
  const read=p=>fs.readFileSync(join(root,p),'utf8');
  const write=(p,v)=>fs.writeFileSync(join(root,p),typeof v==='string'?v:JSON.stringify(v));
  const call=(exit,...args)=>{
    const p=spawnSync(process.execPath,[join(import.meta.dirname,'cli.mjs'),...args,'--json'],
      {cwd:root,env:{...process.env,NODE_TEST_CONTEXT:undefined},encoding:'utf8'});
    assert.equal(p.status,exit,p.stdout+p.stderr);
    return JSON.parse(p.stdout||p.stderr);
  };
  const affected=(exit,...args)=>call(exit,'check','--affected',...args);
  const preview=()=>affected(0,'--dry-run').selection;
  fs.mkdirSync(join(root,'widgets'));
  for(const name of ['history','share','common','unused'])write('widgets/'+name,'ok');
  call(0,'adapter','create','local','--coverage-root','widgets');
  write('.poise/adapters/local.mjs',`
    import fs from 'node:fs';
    export default ({coverage,test})=>{
      const dir=coverage.roots[0];
      const files=[dir+'/'+test.name,dir+'/common'];
      fs.appendFileSync('executed',test.name+' ');
      const passed=files.every(path=>fs.existsSync(path)&&fs.readFileSync(path,'utf8')==='ok');
      return {status:passed?'passed':'failed',coverage:{files}};
    };`);
  for(const id of ['history','share']){
    const path='.poise/journeys/'+id+'.json';
    write(path,{...JSON.parse(read(path)),test:{runner:'local',path:'tests/trips.test.mjs',name:id}});
  }
  return {root,read,write,call,affected,preview};
}

test('report keeps declarations, observations and related steps distinct in both directions',t=>{
  const {root,read,write,call}=project(t);
  const view=(...args)=>coverageReport(args,{root});
  const adapter='.poise/adapters/local.mjs';
  write(adapter,read(adapter).replace('coverage:{files}',"observations:[{name:'price',status:passed?'passed':'failed'}],coverage:{files}"));
  const path='.poise/journeys/share.json';
  const journey=JSON.parse(read(path));
  journey.steps[0].outcomes=[{id:'cent',name:'Extra cent assigned',rules:['rounding'],observation:'price',occurrences:1}];
  write(path,journey);
  const config=view('--rule','rounding');
  assert.equal(config.summary.runtime.observed,null);
  assert.equal(config.rules[0].outcomes[0].status,'not run');
  assert.deepEqual(config.files.map(f=>f.path),['src/trips.mjs']);
  const saved=call(0,'check','--save');
  write('run.json',saved);
  write('executed','');
  const report=call(0,'coverage','--last');
  assert.equal(report.summary.anyPassing,2);
  assert.equal(report.summary.passingOutcome,1);
  assert.equal(report.summary.withGaps,0);
  assert.deepEqual(report.summary.runtime,{roots:['widgets'],targeted:2,reported:2,watched:4,observed:3,shared:1,fallback:null});
  const lookup=p=>view('--last','--file',p);
  const shared=lookup('./widgets/common');
  assert.deepEqual(shared.files[0].observedBy,['trips/history','trips/share']);
  assert.deepEqual(shared.rules.map(r=>r.key),['trips/rounding']);
  assert.deepEqual(lookup('widgets/history').rules,[]);
  assert.equal(lookup('widgets/unused').files[0].state,'not observed');
  assert.equal(lookup('remote/api').files[0].state,'outside scope');
  assert.deepEqual(lookup('src/trips.mjs').files[0].declaredRules,['trips/own_share','trips/rounding']);
  const focused=view('--run','run.json','--rule','trips/rounding');
  assert.deepEqual(focused.files.map(f=>f.path),['src/trips.mjs','widgets/common','widgets/share']);
  assert.match(renderCoverage(focused),/widgets\/common \(shared\)/);
  assert.match(renderCoverage(shared),/Observed in trips\/share/);
  assert.equal(read('executed'),'');
  write('widgets/share','broken');
  assert.equal(lookup('widgets/share').files[0].state,'unknown');
  assert.equal(lookup('widgets/common').files[0].state,'observed');
  assert.equal(view('--last').summary.passingOutcome,0);
  call(1,'check','--affected','--save');
  const failed=lookup('widgets/share');
  assert.equal(failed.overall,false);
  assert.equal(failed.summary.anyPassing,2);
  assert.equal(failed.summary.withGaps,1);
  assert.deepEqual(failed.rules[0].gaps,['failed']);
  assert.equal(failed.journeys[0].status,'failed');
});

test('report hides invalid coverage and does not infer a pass from incomplete observations',t=>{
  const {root,call,write,read}=project(t);
  const path='.poise/journeys/share.json';
  const journey=JSON.parse(read(path));
  journey.steps[0].outcomes=[{id:'cent',name:'Extra cent assigned',rules:['rounding'],observation:'price',occurrences:2}];
  write(path,journey);
  const saved=call(1,'check','--save');
  const row=saved.runs.find(r=>r.name==='share');
  const view=(...args)=>coverageReport(args,{root});
  for(const outcomes of [[],[{id:'cent',status:'passed',observed:1}],Array(2).fill({id:'cent',status:'passed',observed:2})]){
    row.outcomes=outcomes;
    write('run.json',saved);
    const r=view('--run','run.json','--rule','rounding').rules[0];
    assert.equal(r.passingOutcome,false);
    assert.deepEqual(r.gaps,['incomplete']);
  }
  row.coverage.files.pop();
  write('run.json',saved);
  const expired=view('--run','run.json');
  assert.equal(expired.summary.runtime.observed,null);
  assert.equal(expired.summary.anyPassing,0);
  assert.equal(expired.files.some(f=>f.observedBy.length),false);
  write('docs/trips.md',read('docs/trips.md').replace('organiser','guest'));
  const changed=view('--last','--rule','rounding').rules[0];
  assert.equal(changed.review,true);
  assert.equal(changed.hasPassingEvidence,false);
  assert.deepEqual(changed.gaps,['stale','review']);
  for(const flags of [['--file','../x'],['--file','/tmp/x'],['--run','run.json','--last'],
    ['--rule','unknown'],['--rule','rounding','--file','x'],['--last','--last'],['--foo']])
    assert.throws(()=>view(...flags));
});

test('coverage discovers an undeclared file and selects only its journey, including after reuse',t=>{
  const {root,read,write,call,affected,preview}=project(t);
  const original=read('.poise/links/trips.json');
  const base=call(0,'check','--save');
  assert.deepEqual(base.runs.find(r=>r.name==='share').coverage.files,['widgets/common','widgets/share']);
  write('executed','');
  assert.deepEqual(affected(0,'--save').selection.run,[]);
  write('widgets/share','broken');
  const plan=preview();
  assert.deepEqual(plan.run,['trips/share']);
  assert.deepEqual(plan.coverage.affected,{'trips/share':['widgets/share']});
  assert.equal(read('executed'),'');
  const doc=showDocument(['--rule','own_share','--last'],{root,json:true});
  assert.equal(doc.overall,null);
  assert.deepEqual(doc.rules[0].steps.map(s=>s.journeyResult),['passed',null]);
  assert.deepEqual(affected(1,'--save').selection,plan);
  assert.equal(read('executed'),'share ');
  assert.deepEqual(preview().run,['trips/share']);
  write('widgets/share','ok');
  assert.deepEqual(affected(0,'--save').selection.run,['trips/share']);
  assert.deepEqual(preview().run,[]);
  assert.equal(read('.poise/links/trips.json'),original);
  write('widgets/common','broken');
  assert.deepEqual(preview().run,['trips/history','trips/share']);
});

test('failure before the first file stays visible and cannot be reused',t=>{
  const {root,read,write,call,preview}=project(t);
  const adapter='.poise/adapters/local.mjs';
  write(adapter,read(adapter).replace('const dir=',"if(test.name==='share')throw Error('before first hit'); const dir="));
  call(1,'check','--save');
  const doc=showDocument(['--rule','own_share','--last'],{root,json:true});
  assert.equal(doc.overall,false);
  assert.deepEqual(doc.rules[0].steps.map(s=>s.journeyResult),['passed','failed']);
  assert.deepEqual(preview().run,['trips/share']);
  write('widgets/history','changed');
  assert.equal(preview().run.length,4);
});

test('unknown changes, missing reports and damaged inventories fall back to a full plan',t=>{
  const {root,read,write,call,preview}=project(t);
  call(0,'check','--save');
  const full=()=>assert.equal(preview().run.length,4);
  write('widgets/new','ok');
  full();
  fs.unlinkSync(join(root,'widgets/new'));
  write('widgets/unused','new');
  full();
  write('widgets/unused','ok');
  fs.unlinkSync(join(root,'widgets/share'));
  assert.deepEqual(preview().run,['trips/share']);
  write('widgets/share','ok');
  const raw=read(lastRun);
  for(const corrupt of [
    r=>delete r.evidenceKeys.coverage,
    r=>delete r.evidenceKeys.coverage.files['widgets/history'],
    r=>r.runs.find(x=>x.name==='share').coverage.files.pop(),
    r=>delete r.runs.find(x=>x.name==='share').coverage
  ]){
    const r=JSON.parse(raw);
    corrupt(r);
    write(lastRun,r);
    full();
  }
});

test('coverage is scoped to regular files, checks the reported paths and detects concurrent edits',t=>{
  const {root,read,write,call}=project(t);
  const keys=inspect([root]).evidenceKeys;
  for(const files of [undefined,[],['widgets/share','widgets/share'],['/tmp/file'],['widgets/../widgets/share'],
    ['widgets/missing'],['tests/trips.test.mjs'],['widgets\\share'],['__proto__']]){
    assert.throws(()=>finishCoverage(keys,[{key:'trips/share',passed:true,coverage:{files}}]),/coverage/);
  }
  const adapter='.poise/adapters/local.mjs', body=read(adapter);
  write(adapter,body.replace(',coverage:{files}',''));
  assert.match(call(2,'check').error,/coverage/);
  write(adapter,body.replace("fs.appendFileSync", "fs.writeFileSync('widgets/unused','edited'); fs.appendFileSync"));
  assert.match(call(2,'check').error,/Inputs changed/);
  fs.symlinkSync(join(root,'tests'),join(root,'widgets/alias'));
  assert.throws(()=>inspect([root]),/regular coverage source/);
});

test('Playwright attaches per-attempt coverage only for a matching result and opt-in',()=>{
  const journey={key:'shop/pay',test:{path:'e2e/pay.ts',name:'pay'}};
  const item={name:'poise-coverage',contentType:'application/json',
    body:Buffer.from(JSON.stringify({files:['src/pay.ts']})).toString('base64')};
  const attempt={status:'passed',retry:0,attachments:[item]};
  const spec={title:'pay',file:'pay.ts',tests:[{projectName:'web',expectedStatus:'passed',status:'expected',results:[attempt]}]};
  const report={config:{rootDir:'/repo/e2e'},errors:[],suites:[{specs:[spec]}]};
  const row=enabled=>readBatch('/repo',[journey],'web',report,0,[],enabled)[0];
  assert.equal(row(false).coverage,undefined);
  assert.deepEqual(row(true).coverage,{files:['src/pay.ts']});
  attempt.retry=1;
  assert.equal(row(true).coverage,undefined);
  attempt.retry=0;
  attempt.attachments.push(item);
  assert.throws(()=>row(true),/one inline/);
});

test('Vite probe counts entry into block and expression bodies, excluding idle modules and SSR',()=>{
  const plugin=viteCoverage('/repo',['src']);
  const code='const run=()=>()=>2; function strict(){"use strict";return this}';
  assert.equal(plugin.transform(code,'/repo/src2/pay.js'),undefined);
  assert.equal(plugin.transform(code,'/repo/src/pay.js',{ssr:true}),undefined);
  const out=plugin.transform(code,'/repo/src/pay.js');
  const hits=[];
  const {run,strict}=Function('globalThis',out.code+';return {run,strict}')({__poiseFile:p=>hits.push(p)});
  assert.equal(hits.length,0);
  assert.equal(run()(),2);
  assert.equal(strict(),undefined);
  assert.deepEqual(hits,Array(3).fill('src/pay.js'));
});
