import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {spawnSync} from 'node:child_process';
import {example,inspect} from './inspect.mjs';
import {showDocument} from './show.mjs';
import {readBatch} from './playwright-adapter.mjs';

const names=['History [1]','Share (my bill) + €'];
const path='tests/bill.spec.ts';
const batch=names.map(name=>({key:name,test:{name,path}}));
function makeReport(root){
  return {config:{rootDir:join(root,'tests')},errors:[],suites:[{specs:names.map(title=>({
    file:'bill.spec.ts',title,tests:[{projectName:'chromium',status:'expected',
      expectedStatus:'passed',results:[{status:'passed',retry:0}]}]
  }))}]};
}

test('rejects mismatched, skipped, retried, ambiguous and missing executions',()=>{
  const read=(r,status=0)=>readBatch('/app',batch,'chromium',r,status).map(row=>row.passed);
  for(const change of [
    s=>s.file='other.spec.ts',s=>s.title='Other '+s.title,
    s=>s.tests.push(s.tests[0]),s=>s.tests[0].projectName='firefox',
    s=>s.tests[0].expectedStatus='failed',s=>s.tests[0].status='flaky',
    s=>s.tests[0].results[0].status='skipped',s=>s.tests[0].results[0].retry=1,
    s=>s.tests[0].results.push(s.tests[0].results[0]),s=>s.tests=[]
  ]){
    const r=makeReport('/app');
    change(r.suites[0].specs[0]);
    assert.deepEqual(read(r),[false,true],String(change));
  }
  const r=makeReport('/app');
  assert.throws(()=>read(r,1),/outside/);
  r.suites[0].specs.push(r.suites[0].specs[0]);
  assert.deepEqual(read(r),[false,true]);
  r.errors.push({message:'setup failed'});
  assert.throws(()=>read(r),/setup/);
});

test('one external batch supplies two journeys, with independent rule checks and local clips',t=>{
  const root=fs.realpathSync(fs.mkdtempSync(join(tmpdir(),'poise-browser-')));
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  fs.cpSync(join(example,'journeys'),root,{recursive:true});
  const write=(p,v)=>fs.writeFileSync(join(root,p),typeof v==='string'?v:JSON.stringify(v));
  const read=p=>fs.readFileSync(join(root,p),'utf8');
  const config={format:1,repo:'trips',adapters:{playwright:{
    command:[process.execPath,'adapter.mjs'],inputs:['adapter.mjs','fixtures.json'],project:'chromium'
  }}};
  write('.poise/config.json',config);
  write('fixtures.json','{}');
  write(path,"import {test} from '@playwright/test';\n"+names.map(n=>'test('+JSON.stringify(n)+',async()=>{});').join('\n'));
  for(const [i,id] of ['history','share'].entries()){
    const file='.poise/journeys/'+id+'.json';
    write(file,{...JSON.parse(read(file)),test:{runner:'playwright',path,name:names[i]}});
  }
  write('adapter.mjs',`
    import fs from 'node:fs';
    import assert from 'node:assert/strict';
    import {join} from 'node:path';
    const names=JSON.parse(process.env.STELE_TEST_NAMES);
    assert.deepEqual(names,${JSON.stringify(names)});
    const [file,flag,grep,reporter]=process.argv.slice(2);
    assert.equal(process.env.STELE_TEST_FILE,'tests/bill.spec.ts');
    assert.ok(new RegExp(file).test(join(process.cwd(),process.env.STELE_TEST_FILE)));
    assert.equal(flag,'--grep');
    assert.equal(reporter,'--reporter=json');
    for(const n of names)assert.ok(new RegExp(grep).test('chromium bill.spec.ts '+n));
    fs.appendFileSync('calls','1');
    const report=(${makeReport.toString()})(process.cwd());
    const test=report.suites[0].specs[0].tests[0];
    const video=join(process.cwd(),'history.webm');
    fs.writeFileSync(video,'test');
    test.results[0].attachments=[{name:'video',contentType:'video/webm',path:video}];
    if(process.env.MODE==='missing')process.exit(0);
    if(process.env.MODE==='fail'){
      test.results[0].status='failed';
      test.status='unexpected';
      process.exitCode=1;
    }
    fs.writeFileSync(process.env.PLAYWRIGHT_JSON_OUTPUT_FILE,JSON.stringify(report));
  `);
  const check=(mode,status)=>{
    const p=spawnSync(process.execPath,[join(import.meta.dirname,'cli.mjs'),'check','--json'],{
      cwd:root,encoding:'utf8',env:{...process.env,NODE_TEST_CONTEXT:undefined,MODE:mode}});
    assert.equal(p.status,status,p.stderr+p.stdout);
    return JSON.parse(p.stdout);
  };
  inspect([root]);
  assert.ok(!fs.existsSync(join(root,'calls')));
  const ok=check('pass',0);
  assert.equal(read('calls'),'1');
  assert.equal(ok.summary.journeys.passed,2);
  assert.equal(ok.clips['trips/history'],join(root,'history.webm'));
  write('result.json',ok);
  const show=()=>showDocument(['--rule','own_share','--run','result.json'],{root});
  assert.equal(show().evidence,'matching');
  assert.ok(show().rules[0].steps.some(s=>s.recording==='history.webm'));
  fs.renameSync(join(root,'.poise/links/trips.json'),join(root,'.poise/links/bills.json'));
  assert.equal(show().evidenceMatch,'equivalent');
  assert.ok(show().rules[0].steps.some(s=>s.recording==='history.webm'));
  assert.equal(read('calls'),'1');
  write('fixtures.json','{"changed":true}');
  assert.equal(show().evidence,'partial');
  assert.equal(show().overall,null);
  assert.equal(show().rules[0].checks[0].result,'passed');
  assert.ok(show().rules[0].steps.every(s=>s.journeyStale&&!s.journeyResult&&!s.recording));
  const failed=check('fail',1);
  write('result.json',failed);
  write('.poise/links/bills.json',read('.poise/links/bills.json')+'\n');
  assert.equal(show().evidenceMatch,'equivalent');
  assert.equal(show().overall,false);
  assert.equal(failed.verifier.verdicts.overall,'pass');
  assert.equal(failed.summary.journeys.passed,1);
  assert.equal(check('missing',1).summary.journeys.passed,0);
  write('tests/trips.test.mjs',read('tests/trips.test.mjs').replace('333,334,333','333,333,334'));
  const rule=check('pass',1);
  assert.equal(rule.summary.journeys.passed,2);
  assert.equal(rule.summary.ruleChecks.passed,1);
  assert.equal(rule.verifier.verdicts.execution,'failed');
});
