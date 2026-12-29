import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {spawnSync} from 'node:child_process';
import {fileURLToPath} from 'node:url';
import {discoverOutcomes,example,inspect} from './inspect.mjs';
import {reconcile} from './reconcile.mjs';
import {directory} from './sources.mjs';
import {queryScreens} from './screens.mjs';
import {showDocument,renderDocument} from './show.mjs';
import {readBatch} from './playwright-adapter.mjs';
import {reconcileOutcomes} from './outcome-links.mjs';
import OutcomeReporter from './playwright-reporter.mjs';

const path='tests/web.spec.ts',name='Open bill',file='.poise/journeys/share.json';
const code=`import {test,expect} from '@playwright/test';
test('Open bill',async({page})=>{
  await expect(page.locator("article")).toBeVisible();
  expect(await page.title()).toBe('My share');
});`;
function setup(t){
  const root=fs.realpathSync(fs.mkdtempSync(join(tmpdir(),'poise-observations-')));
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  fs.cpSync(join(example,'journeys'),root,{recursive:true});
  const write=(f,v)=>fs.writeFileSync(join(root,f),typeof v==='string'?v:JSON.stringify(v));
  write(path,code);
  const journey={id:'share',name,steps:[
    {id:'split_cost',action:'Go to expenses',rules:[]},
    {id:'open_message',action:'Leo opens the bill',rules:['rounding','own_share']},
  ],test:{runner:'playwright',name,path}};
  write(file,journey);
  const {candidates}=discoverOutcomes(root,'share');
  assert.equal(candidates.length,2);
  const step=journey.steps[1];
  step.outcomes=candidates.map(({fingerprint},i)=>({
    id:'outcome_'+i,name:i?'The title matches':'The bill is visible',
    rules:i?['own_share']:['rounding','own_share'],occurrences:2,fingerprint
  }));
  write(file,journey);
  const target=()=>inspect([root]).journeys.find(j=>j.key==='trips/share');
  return {root,write,journey,step,target};
}

test('the evidence key preserves assertion mappings and step order through linkage moves',t=>{
  const {root,step,write,journey}=setup(t);
  const key=()=>inspect([root]).evidenceKey;
  const original=key();
  const moved='.poise/journeys/moved.json';
  fs.renameSync(join(root,file),join(root,moved));
  write(moved,JSON.stringify(journey,null,4));
  assert.equal(key(),original);
  step.outcomes[0].rules.pop();
  write(moved,journey);
  assert.notEqual(key(),original);
  step.outcomes[0].rules.push('own_share');
  journey.steps.reverse();
  write(moved,journey);
  assert.notEqual(key(),original);
});

test('a document or link file used as a runner input retains literal file identity',t=>{
  const {root,write}=setup(t);
  const key=()=>inspect([root]).evidenceKey;
  const inputs=['docs/trips.md','.poise/links/trips.json'];
  write('.poise/config.json',{format:1,repo:'trips',adapters:{
    playwright:{command:['node','run.mjs'],project:'chromium',inputs}
  }});
  const original=key();
  for(const path of inputs){
    const text=fs.readFileSync(join(root,path),'utf8');
    write(path,text+'\n');
    assert.notEqual(key(),original);
    write(path,text);
    assert.equal(key(),original);
  }
});

test('multiple and empty rule links survive navigation, discovery and view filtering',t=>{
  const {root,step,write,journey}=setup(t);
  const screen=rule=>queryScreens([root,'--screen','bill','--journey','share',...rule]).screens[0];
  assert.deepEqual(screen([]).visits.find(v=>v.step==='trips/split_cost').rules,[]);
  for(const id of step.rules){
    const visits=screen(['--rule',id]).visits;
    assert.equal(visits.length,2);
    assert.ok(visits.every(v=>v.step==='trips/open_message'));
    const rule=showDocument(['--rule',id],{root}).rules[0];
    const steps=rule.steps.filter(s=>s.journey==='trips/share');
    assert.equal(steps.length,1);
    assert.equal(steps[0].outcomes.length,id==='own_share'?2:1);
  }
  step.outcomes[0].rules=['other'];
  write(file,journey);
  assert.throws(()=>inspect([root]),/unresolved other/);
  step.rules=['own_share'];
  step.outcomes[0].rules=['rounding'];
  write(file,journey);
  assert.throws(()=>inspect([root]),/outside/);
  step.check='reader';
  write(file,journey);
  assert.throws(()=>inspect([root]),/oneOf/);
});

test('static fingerprints survive whitespace and require review for changed or ambiguous expressions',t=>{
  const {root,write,target}=setup(t);
  const before=target().outcomes;
  write(path,'\n\n'+code.replace('page.title()', 'page.title( )'));
  const after=target().outcomes;
  assert.equal(after[1].line,before[1].line+2);
  assert.ok(after[1].column>before[1].column);
  write(path,code.replace('My share','Your share'));
  assert.equal(target().outcomes[1].review,'changed or missing');
  const line=code.split('\n')[2];
  write(path,code.replace(line,line+'\n'+line));
  assert.equal(target().outcomes[0].review,'ambiguous');
  assert.equal(discoverOutcomes(root,'share').candidates[0].unique,false);
});

test('polling checks require an event at every explicitly grouped source location',t=>{
  const {root,write,target,journey,step}=setup(t);
  const assertion='  await expect.poll(() => page.locator("article").count()).toBe(1);';
  const original=code.replace(code.split('\n')[2],assertion+'\n'+assertion);
  write(path,original);
  const {candidates}=discoverOutcomes(root,'share');
  assert.equal(candidates.length,3);
  assert.equal(candidates[0].unique,false);
  assert.equal(candidates[0].column,assertion.indexOf('toBe')+1);
  step.outcomes=[{...step.outcomes[0],fingerprint:candidates[0].fingerprint}];
  write(file,journey);
  assert.equal(target().outcomes[0].review,'ambiguous');
  step.outcomes[0].sourceCount=2;
  write(file,journey);
  const j=target();
  const events=j.outcomes[0].locations.map(loc=>({...loc,status:'passed'}));
  const execution={projectName:'chromium',status:'expected',expectedStatus:'passed',
    results:[{retry:0,startTime:'now',status:'passed'}]};
  const report={config:{rootDir:root},suites:[{specs:[{file:path,title:name,id:'s',tests:[execution]}]}],errors:[]};
  const observe=events=>readBatch(root,[j],'chromium',report,0,
    [{file:join(root,path),name,id:'s',project:'chromium',start:'now',retry:0,status:'passed',events}])[0].outcomes[0];
  assert.equal(observe(events).status,'passed');
  assert.equal(observe([events[0],events[0]]).status,'incomplete');
  assert.equal(observe(events.slice(1)).status,'incomplete');
  assert.equal(observe([{...events[0],status:'failed'}]).status,'failed');
  const base=fs.mkdtempSync(join(tmpdir(),'poise-poll-'));
  t.after(()=>fs.rmSync(base,{recursive:true,force:true}));
  fs.cpSync(root,base,{recursive:true});
  write(path,'\n'+original);
  assert.equal(reconcileOutcomes(root,directory(base),true).counts.stable,1);
  write(path,original.replace('toBe(1)','toBe(3)'));
  assert.ok(target().outcomes[0].review);
  const changed=reconcileOutcomes(root,directory(base),true);
  assert.equal(changed.review,1);
  assert.deepEqual(changed.files,[]);
  step.outcomes[0].occurrences=3;
  write(file,journey);
  assert.throws(()=>target(),/one occurrence/);
});

test('only exact, complete attempts supply evidence and a later failure preserves previous outcomes',t=>{
  const {root,target}=setup(t);
  const j=target();
  const result={startTime:'2026-01-01T00:00:00.000Z',retry:0,status:'failed'};
  const execution={projectName:'chromium',status:'unexpected',expectedStatus:'passed',results:[result]};
  const spec={id:'s',file:path,title:name,tests:[execution]};
  const report={config:{rootDir:root},suites:[{specs:[spec]}],errors:[]};
  const events=j.outcomes.flatMap(({line,column},i)=>[0,1].map(n=>({line,column,status:i&&n?'failed':'passed'})));
  const attempt={id:'s',name,file:join(root,path),retry:0,project:'chromium',start:result.startTime,status:'failed',events};
  const read=(...attempts)=>readBatch(root,[j],'chromium',report,1,attempts)[0].outcomes.map(o=>o.status);
  assert.deepEqual(read(attempt),['passed','failed']);
  for(const mismatch of [{retry:1},{start:''},{project:'other'},{file:'other'},{name:'other'},{id:'other'},{status:'passed'}])
    assert.deepEqual(read({...attempt,...mismatch}),['incomplete','incomplete']);
  assert.deepEqual(read(attempt,attempt),['incomplete','incomplete']);
  assert.deepEqual(read(),['incomplete','incomplete']);
  for(const rows of [events.slice(1),[...events,events[0]],[{...events[0],status:'skipped'},...events.slice(1)]])
    assert.deepEqual(read({...attempt,events:rows}),['incomplete','failed']);
  execution.results.push(result);
  assert.deepEqual(read(attempt),['incomplete','incomplete']);
});

test('reporter isolates calls by attempt and omits assertion titles, arguments, errors and unlocated events',t=>{
  const {root}=setup(t);
  const dest=join(root,'observations.json');
  const key='POISE_PLAYWRIGHT_OUTPUT',previous=process.env[key];
  t.after(()=>{if(previous===undefined)delete process.env[key];else process.env[key]=previous;});
  process.env[key]=dest;
  const reporter=new OutcomeReporter();
  const tcase={id:'s',title:name,parent:{project:()=>({name:'chromium'})},location:{file:path}};
  const a={startTime:new Date(),status:'passed',retry:0},b={...a,status:'failed'};
  const step={category:'expect',title:'private',location:{file:path,line:3,column:4}};
  for(const skip of [{category:'hook'},{location:undefined},{location:{file:'wrong.ts'}}])
    reporter.onStepEnd(tcase,a,{...step,...skip});
  reporter.onStepEnd(tcase,b,{...step,error:Error('private'),parent:{category:'test.step',title:'poise:91:7'}});
  reporter.onStepEnd(tcase,a,step);
  reporter.onTestEnd(tcase,a);
  reporter.onTestEnd(tcase,b);
  reporter.onEnd();
  const body=fs.readFileSync(dest,'utf8');
  assert.doesNotMatch(body,/private/);
  assert.equal(JSON.parse(body)[1].events[0].site,'91:7');
  assert.deepEqual(JSON.parse(body).map(r=>r.events.map(e=>e.status)),[['passed'],['failed']]);
});

test('a green journey with missing observations blocks the CLI without changing independent rule checks',t=>{
  const {root,write,journey,step}=setup(t);
  write('.poise/config.json',{repo:'trips',format:1,adapters:{playwright:{
    command:[process.execPath,'browser.mjs'],project:'chromium',inputs:['browser.mjs']
  }}});
  write('browser.mjs',`
    import fs from 'node:fs';
    import assert from 'node:assert/strict';
    assert.match(process.argv.at(-1),/^--reporter=json,.*playwright-reporter.mjs$/);
    const result={status:'passed',startTime:'now',retry:0};
    const execution={projectName:'chromium',status:'expected',expectedStatus:'passed',results:[result]};
    const spec={id:'id',file:'${path}',title:'${name}',tests:[execution]};
    fs.writeFileSync(process.env.PLAYWRIGHT_JSON_OUTPUT_FILE,JSON.stringify({
      config:{rootDir:process.cwd()},errors:[],suites:[{specs:[spec]}]
    }));
  `);
  const run=()=>spawnSync(process.execPath,[fileURLToPath(new URL('./cli.mjs',import.meta.url)),
    'check','--save','--json'],{cwd:root,encoding:'utf8'});
  const result=run();
  assert.equal(result.status,1,result.stderr);
  const report=JSON.parse(result.stdout);
  assert.equal(report.summary.ruleChecks.passed,2);
  assert.equal(report.summary.journeys.passed,2);
  assert.deepEqual(report.summary.outcomes,{passed:0,total:2});
  assert.equal(report.passed,false);
  const view=()=>showDocument(['--rule','own_share','--last'],{root});
  assert.match(renderDocument(view()),/incomplete \(0 of 2 observed\) · The bill is visible/);
  assert.doesNotMatch(renderDocument(view()),/sha256|toBeVisible/);
  step.outcomes[0].name='Changed wording';
  write(file,journey);
  assert.equal(view().evidence,'partial');
  assert.equal(view().rules[0].checks[0].result,'passed');
  const changed=view().rules[0].steps.find(s=>s.journey==='trips/share');
  assert.equal(changed.journeyResult,null);
  assert.equal(changed.outcomes[0].status,null);
  assert.equal(changed.outcomes[0].stale,true);
  assert.equal(changed.outcomes[1].status,'incomplete');
  assert.doesNotMatch(renderDocument(view()),/incomplete ·|Outcome · passed/);
});

test('one rule edit expires only its own claims, including one side of a shared observation',t=>{
  const {root,write}=setup(t);
  const {snapshots,evidenceKey,evidenceKeys}=inspect([root]);
  write('clip.webm','recording');
  const report={snapshots,evidenceKey,evidenceKeys,passed:false,clips:{'trips/share':'clip.webm','trips/history':'clip.webm'},
    runs:[
      {key:'trips/extra_cent',passed:false,detail:'old rule failure'},
      {key:'trips/reader',passed:true},{key:'trips/history',passed:true},
      {key:'trips/share',passed:false,detail:'old journey failure',outcomes:[
        {id:'outcome_0',status:'passed',observed:2},{id:'outcome_1',status:'failed',observed:1}
      ]}
    ]};
  write('report.json',report);
  const view=(id)=>showDocument(['--rule',id,'--run','report.json'],{root});
  const doc='docs/trips.md',before=fs.readFileSync(join(root,doc),'utf8');
  write(doc,before.replace('organiser','payer'));
  const changed=view('rounding'),unchanged=view('own_share');
  assert.equal(changed.evidence,'stale');
  assert.equal(changed.rules[0].checks[0].failure,null);
  assert.equal(changed.rules[0].steps[0].outcomes[0].observed,undefined);
  assert.doesNotMatch(renderDocument(changed),/old .* failure|Watch journey|passed/);
  assert.equal(unchanged.evidence,'partial');
  assert.equal(unchanged.overall,null);
  assert.equal(unchanged.rules[0].checks[0].result,'passed');
  const [history,share]=unchanged.rules[0].steps;
  assert.equal(history.journeyResult,'passed');
  assert.equal(history.recording,'clip.webm');
  assert.equal(share.journeyResult,null);
  assert.equal(share.journeyFailure,null);
  assert.equal(share.recording,null);
  assert.deepEqual(share.outcomes.map(o=>o.status),['passed','failed']);
  assert.match(renderDocument(unchanged),/Journey · rerun needed/);
  assert.match(renderDocument(unchanged),/Outcome · failed/);
  write('report.json',{...report,evidenceKeys:undefined});
  assert.equal(view('own_share').evidence,'stale');
  write('report.json',report);
  write(doc,before+'\nA possible unmarked replacement.\n');
  assert.equal(view('own_share').evidence,'stale');
  write(doc,before);
  assert.equal(view('rounding').overall,false);
  assert.equal(view('rounding').rules[0].checks[0].failure,'old rule failure');
});

test('changing relevance or dropping a required observation needs base review even with unchanged tests',t=>{
  const {root,write,journey,step}=setup(t);
  const base=fs.mkdtempSync(join(tmpdir(),'poise-baseline-'));
  t.after(()=>fs.rmSync(base,{recursive:true,force:true}));
  fs.cpSync(root,base,{recursive:true});
  const compare=()=>reconcile(directory(base),directory(root)).rows.find(row=>row.key==='trips/share');
  assert.equal(compare().status,'stable');
  step.outcomes.pop();
  write(file,journey);
  assert.equal(compare().reason,'obligation-changed');
  const original=JSON.parse(fs.readFileSync(join(base,file)));
  original.steps[0].rules=['rounding'];
  write(file,original);
  assert.equal(compare().reason,'obligation-changed');
});

test('one observation cannot be silently counted twice within a journey',t=>{
  const {write,target,journey,step}=setup(t);
  step.outcomes[1].fingerprint=step.outcomes[0].fingerprint;
  write(file,journey);
  assert.throws(target,/Repeated mapping/);
});

test('relevance alone keeps the journey visible without granting the rule evidence',t=>{
  const {root,write,journey,step}=setup(t);
  step.outcomes.shift();
  write(file,journey);
  const view=showDocument(['--rule','rounding'],{root});
  assert.equal(view.rules[0].steps[0].outcomes.length,0);
  assert.match(renderDocument(view),/No outcome is linked/);
  assert.doesNotMatch(renderDocument(view),/The title matches/);
});

test('shared matcher events require the actual call site regardless of order, retries or missing events',t=>{
  const {root,target}=setup(t);
  const journey=target();
  const [a,b]=journey.outcomes;
  Object.assign(a,{site:'20:4'});
  Object.assign(b,{site:'35:7',line:a.line,column:a.column});
  const result={startTime:'now',retry:0,status:'failed'};
  const execution={projectName:'chromium',status:'unexpected',expectedStatus:'passed',results:[result]};
  const spec={id:'s',file:path,title:name,tests:[execution]};
  const report={config:{rootDir:root},suites:[{specs:[spec]}],errors:[]};
  const attempt={id:'s',name,file:join(root,path),retry:0,project:'chromium',start:result.startTime,status:'failed'};
  const read=events=>readBatch(root,[journey],'chromium',report,1,[{...attempt,events}])[0].outcomes.map(o=>o.status);
  const event=(site,status='passed')=>({line:a.line,column:a.column,site,status});
  assert.deepEqual(read([event(b.site,'failed'),event(a.site),event(b.site),event(a.site)]),['passed','failed']);
  assert.deepEqual(read([event(a.site,'failed'),event(b.site)]),['failed','incomplete']);
  assert.deepEqual(read([event(),event()]),['incomplete','incomplete']);
  assert.deepEqual(read([event(a.site),event(a.site),event(a.site),event('55:1')]),['incomplete','incomplete']);
});
