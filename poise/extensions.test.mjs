import {test} from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {spawnSync} from 'node:child_process';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {fileURLToPath} from 'node:url';
import {runExtension} from './extensions.mjs';
import {nativeProbe,withBuildCopy} from './native-probes.mjs';
import {createHash} from 'node:crypto';

const cli=fileURLToPath(new URL('./cli.mjs',import.meta.url));
function fixture(t){
  const root=fs.realpathSync(fs.mkdtempSync(join(tmpdir(),'poise-extension-')));
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  const write=(path,data)=>fs.writeFileSync(join(root,path),data);
  const call=(args,status=0)=>{
    const p=spawnSync(process.execPath,[cli,...args,'--json'],{encoding:'utf8',cwd:root,env:{...process.env,NODE_TEST_CONTEXT:undefined}});
    assert.equal(p.status,status,p.stderr+p.stdout);
    return JSON.parse(p.stdout||p.stderr);
  };
  return {root,write,call};
}
const link=['journey','add','open_bill','--runner','demo','--test','Bill.swift#testSplit'];
const module='.poise/adapters/demo.mjs';

for(const [file,method,statement] of [
  ['Bill.swift','func testSplit()', 'XCTAssertEqual(price, 42)'],
  ['Bill.kt','fun testSplit()', 'assertEquals(42, price)']
])test('native '+file+' evidence requires a current assertion event',t=>{
  const {root,call,write}=fixture(t);
  call(['init','--example','anchors']);
  const original=method+' {\n  '+statement+'\n}';
  write(file,original);
  call(['adapter','create','demo']);
  call(['journey','add','pay','--runner','demo','--test',file+'#testSplit','--rule','a7f3']);
  const [candidate]=call(['outcomes','pay']).candidates;
  assert.equal(candidate.expression,statement);
  const path='.poise/journeys/pay.json';
  const data=JSON.parse(fs.readFileSync(join(root,path)));
  data.steps[0].outcomes=[{id:'total',name:'Total',rules:['a7f3'],fingerprint:candidate.fingerprint,occurrences:1}];
  write(path,JSON.stringify(data));
  write(module,"export default ()=>({status:'passed'})");
  assert.equal(call(['check'],1).runs.find(r=>r.outcomes).outcomes[0].status,'incomplete');
  write(module,`export default ({test,probe})=>{
    const [event]=probe.source.match(/POISE_[0-9a-f]+_0_passed/);
    probe.collect(test.path.endsWith('.kt')?'INSTRUMENTATION_STATUS: poise='+event+'\\nINSTRUMENTATION_STATUS_CODE: 2':event);
    return {status:'passed'};
  }`);
  assert.equal(call(['check','--save']).summary.outcomes.passed,1);
  const show=()=>call(['show','--rule','a7f3','--last']).rules[0].steps[0].outcomes[0];
  assert.equal(show().line,2);
  assert.equal(show().status,'passed');
  assert.equal(fs.readFileSync(join(root,file),'utf8'),original);
  const baseline=fs.mkdtempSync(join(tmpdir(),'poise-native-base-'));
  t.after(()=>fs.rmSync(baseline,{force:true,recursive:true}));
  fs.cpSync(root,baseline,{recursive:true});
  const reconcile=['reconcile','.','--base-dir',baseline,'--outcomes','--apply'];
  write(file,'\n'+original);
  assert.equal(call(reconcile).counts.stable,1);
  write(file,original.replace('42','43'));
  assert.equal(call(reconcile,1).counts.review,1);
  assert.equal(call(['inspect']).journeys[0].outcomes[0].review,'changed or missing');
  assert.notEqual(show().status,'passed');
});

test('native events cannot substitute an old session or repeat a grouped site',()=>{
  const code='XCTAssertTrue(ready())';
  const fingerprint='sha256:'+createHash('sha256').update(code).digest('hex');
  const probe=()=>nativeProbe({path:'T.swift'},code+'\n'+code,
    [{fingerprint,locations:[{line:1,endLine:1},{line:2,endLine:2}]}]);
  const run=probe(),event=p=>p.source.match(/POISE_[0-9a-f]+_0_passed/)[0];
  run.collect(event(probe()));
  assert.deepEqual(run.observations(),[]);
  run.collect(event(run).replace('passed','failed'));
  assert.deepEqual(run.observations(),[{name:fingerprint,status:'failed'}]);
  run.collect(event(run));
  assert.throws(()=>run.observations(),/Repeated/);
  assert.throws(()=>nativeProbe({path:'T.swift'},code+' ',[{fingerprint:'stale',line:1,endLine:1}]),/changed/);
});

test('probe builds only in a disposable copy of the app',t=>{
  const root=fs.mkdtempSync(join(process.cwd(),'native-test-'));
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  const file=join(root,'T.kt');
  fs.writeFileSync(file,'original');
  let staged;
  assert.throws(()=>withBuildCopy(root,file,'original','modified',cwd=>{
    staged=cwd;
    assert.equal(fs.readFileSync(join(cwd,'T.kt'),'utf8'),'modified');
    throw Error('build failed');
  }),/build failed/);
  assert.ok(staged&&!fs.existsSync(staged));
  assert.equal(fs.readFileSync(file,'utf8'),'original');
});

test('create a runner, inspect it without execution and run a journey with no rules',t=>{
  const {root,call,write}=fixture(t);
  call(['init']);
  call(['adapter','create','demo','--dry-run']);
  assert.ok(!fs.existsSync(join(root,module)));
  call(['adapter','create','demo','--option','platform=ios']);
  assert.deepEqual(call(['adapter','list']).installed,['demo']);
  write('Bill.swift','func testSplit() {}');
  call(link);
  assert.match(call(['check'],1).runs[0].detail,/Implement this adapter/);
  write(module,`import fs from 'node:fs';
    fs.writeFileSync('executed','yes');
    export default ({version,test,options})=>{
      console.log('runner noise');
      return {status:version===1&&options.platform==='ios'&&test.path==='Bill.swift'&&test.name==='testSplit'?'passed':'failed'};
    }`);
  call(['inspect']);
  assert.ok(!fs.existsSync(join(root,'executed')));
  const result=call(['check']);
  assert.deepEqual(result.summary.journeys,{total:1,passed:1});
  assert.match(result.verifier.skipped,/No rules/);
  assert.ok(fs.existsSync(join(root,'executed')));
  assert.equal(fs.readFileSync(join(root,'.poise/.local/.gitignore'),'utf8').trim(),'*');
});

test('named observations supply verifier evidence and invalidate after adapter edits',t=>{
  const {root,call,write}=fixture(t);
  call(['init','--example','anchors']);
  const path='.poise/links/hotel.json', links=JSON.parse(fs.readFileSync(join(root,path)));
  delete links.checks;
  write(path,JSON.stringify(links));
  write('Bill.swift','func testSplit() {}');
  write('state.txt','pass');
  const body=`import fs from 'node:fs';
    export default ({artifacts})=>{
      const recording=artifacts+'/result.mp4';
      fs.writeFileSync(recording,'fixture');
      return {status:'passed',recording,observations:[{name:'price',status:'passed'}]};
    }`;
  write('external.mjs',body);
  call(['adapter','add','demo','--from','external.mjs','--input','state.txt']);
  call([...link,'--rule','a7f3','--observation','price']);
  const run=call(['check','--save']);
  assert.equal(run.verifier.verdicts.execution,'passed');
  assert.equal(run.summary.outcomes.passed,1);
  const show=()=>call(['show','--rule','a7f3','--last']).rules[0].steps[0];
  assert.match(show().recording,/result.mp4$/);
  write('state.txt','other');
  assert.equal(show().recording,null);
  write('state.txt','pass');
  // Compare with a separate root, so source scanning does not see duplicate code.
  const baseline=fs.mkdtempSync(join(tmpdir(),'poise-base-'));
  t.after(()=>fs.rmSync(baseline,{force:true,recursive:true}));
  fs.cpSync(root,baseline,{recursive:true});
  const compare=['reconcile','.','--base-dir',baseline];
  assert.equal(call(compare).review,0);
  write(module,body.replace("name:'price'","name:'some other outcome'"));
  assert.equal(show().journeyResult,null);
  assert.ok(call(compare,1).rows.some(x=>x.key.endsWith('/open_bill')&&x.reason==='body-changed'));
  const missing=call(['check'],1);
  assert.equal(missing.summary.outcomes.passed,0);
  assert.equal(missing.runs[0].outcomes[0].status,'incomplete');
});

test('named failures preserve numeric comparisons in check, coverage and current rule views',t=>{
  const {root,call,write}=fixture(t);
  const prior=process.env.POISE_FAILURE_VALUES;
  t.after(()=>{if(prior===undefined)delete process.env.POISE_FAILURE_VALUES;else process.env.POISE_FAILURE_VALUES=prior});
  delete process.env.POISE_FAILURE_VALUES;
  call(['init','--example','anchors']);
  write('Bill.swift','func testSplit() {}');
  call(['adapter','create','demo']);
  call([...link,'--rule','a7f3','--observation','price']);
  const comparison={expected:0,actual:7,operator:'lt'};
  const adapter=(status,value)=>write(module,'export default ()=>('+JSON.stringify({
    status,observations:[{name:'price',status,comparison:value}]
  })+')');
  adapter('failed',comparison);
  const report=call(['check','--save'],1);
  assert.deepEqual(report.runs.find(r=>r.outcomes).outcomes[0].comparison,comparison);
  const show=()=>call(['show','--rule','a7f3','--last']).rules[0].steps[0].outcomes[0];
  assert.deepEqual(show().comparison,comparison);
  const cov=call(['coverage','--last']);
  assert.deepEqual(cov.rules.find(r=>r.key.endsWith('/a7f3')).outcomes[0].comparison,comparison);
  const cliOutput=spawnSync(process.execPath,[cli,'show','--rule','a7f3','--last'],{cwd:root,encoding:'utf8'});
  assert.match(cliOutput.stdout,/Expected < 0 · Actual 7/);
  process.env.POISE_FAILURE_VALUES='0';
  assert.equal(call(['check'],1).runs.find(r=>r.outcomes).outcomes[0].comparison,undefined);
  adapter('passed',comparison);
  assert.equal(show().comparison,undefined);
  assert.match(call(['check'],1).runs.find(r=>r.outcomes).detail,/Invalid adapter result/);
  adapter('failed',{actual:'private',expected:2});
  assert.match(call(['check'],1).runs.find(r=>r.outcomes).detail,/Invalid adapter result/);
});

test('the adapter host fails closed on malformed, missing, duplicate and failed observations',t=>{
  const {root,write}=fixture(t);
  fs.mkdirSync(join(root,'.poise/adapters'),{recursive:true});
  const run=(source,options={})=>{
    write(module,source);
    return runExtension(root,{test:{name:'demo',runner:'demo'},key:'repo/demo',
      outcomes:[{id:'cost',observation:'price',occurrences:1}]},{module,...options});
  };
  for(const body of ['null','true','{passed:true}',"{status:'skipped'}","{status:'passed',observations:[{}]}",
    "{status:'passed',recording:'/etc/hosts'}","{status:'passed',unexpected:true}"]){
    assert.equal(run('export default ()=>('+body+')').passed,false);
  }
  assert.equal(run('process.exit(0)').passed,false);
  assert.equal(run('export default ()=>{process.exitCode=1;return {status:"passed"}}').passed,false);
  const event={name:'price',status:'passed'};
  const result=events=>run('export default ()=>('+JSON.stringify({status:'passed',observations:events})+')');
  assert.equal(result([event,event]).outcomes[0].status,'incomplete');
  assert.equal(result([{...event,status:'failed'}]).passed,false);
  assert.match(run('export default ()=>{while(true){}}',{timeoutSeconds:1}).detail,/timed out/);
});

test('registration validates before writing and protects existing definitions',t=>{
  const {root,call,write}=fixture(t);
  call(['init']);
  const original=fs.readFileSync(join(root,'.poise/config.json'),'utf8');
  for(const name of ['playwright','vitest','node','constructor','../external','__proto__'])call(['adapter','create',name],2);
  call(['adapter','create','demo','--input','missing'],2);
  call(['adapter','add','xcuitest'],2);
  call(link,2);
  assert.equal(fs.readFileSync(join(root,'.poise/config.json'),'utf8'),original);
  assert.ok(!fs.existsSync(join(root,module)));
  write('cypress.config.ts','export default {}');
  assert.deepEqual(call(['adapter','add','cypress']).adapter.inputs,['cypress.config.ts']);
  call(['adapter','add','xcuitest','--scheme','App','--destination','platform=iOS Simulator,name=iPhone']);
  call(['adapter','create','demo']);
  call(['adapter','create','demo'],2);
  write('Bill.swift','func testSplit() {}');
  call([...link,'--rule','missing'],2);
  call(link);
  call(link,2);
  assert.equal(call(['inspect']).journeys.length,1);
});

test('Cypress matches a single title path and rejects duplicates, retries and sibling failures',t=>{
  const {root,write}=fixture(t);
  const file='cypress/e2e/bill.cy.js';
  const registration={module:'.poise/adapters/cypress.mjs'};
  const journey={key:'shop/bill',test:{runner:'cypress',path:file,suite:['Bill'],name:'amount'}};
  fs.mkdirSync(join(root,'.poise/adapters'),{recursive:true});
  fs.copyFileSync(new URL('./adapters/cypress.mjs',import.meta.url),join(root,registration.module));
  fs.mkdirSync(join(root,'node_modules/cypress'),{recursive:true});
  const hit={state:'passed',attempts:[{state:'passed'}],title:['Bill','amount']};
  function verdict(tests,totalFailed=0){
    const report={runs:[{spec:{absolute:join(root,file)},tests}],totalFailed};
    write('node_modules/cypress/index.js','module.exports={run:()=>('+JSON.stringify(report)+')}');
    return runExtension(root,journey,registration).passed;
  }
  assert.equal(verdict([hit]),true);
  assert.equal(verdict([hit,hit]),false);
  assert.equal(verdict([hit],1),false);
  assert.equal(verdict([{...hit,title:['Other','amount']}]),false);
  assert.equal(verdict([{...hit,attempts:[{state:'failed'},{state:'passed'}]}]),false);
  assert.equal(verdict([{...hit,state:'pending'}]),false);
});

test('offline guide exposes the enforced schema and example source before init',t=>{
  const {call,root}=fixture(t);
  const guide=call(['adapter','guide']);
  assert.deepEqual(guide.resultSchema.required,['status']);
  assert.equal(guide.requestExample.version,1);
  for(const name of guide.examples){
    const detail=call(['adapter','guide',name]);
    assert.match(detail.example.source,/export default/);
    assert.equal(detail.example.name,name);
  }
  call(['adapter','guide','../untrusted'],2);
  assert.deepEqual(fs.readdirSync(root),[]);
});

test('Android example checks exact completion using simulated adb output',async t=>{
  const {root,write}=fixture(t);
  const {default:run}=await import('./recipes/android.mjs');
  write('adb','#!/bin/sh\ncat "$(dirname "$0")/report"\n');
  fs.chmodSync(join(root,'adb'),0o755);
  const path=process.env.PATH;
  process.env.PATH=root+':'+path;
  t.after(()=>{process.env.PATH=path;});
  const args={test:{name:'demo.BillTest#readShare'},options:{serial:'emulator-5554',instrumentation:'demo.test/androidx.test.runner.AndroidJUnitRunner'}};
  const check=text=>{write('report',text);return run(args);};
  const event=code=>['INSTRUMENTATION_STATUS: class=demo.BillTest','INSTRUMENTATION_STATUS: test=readShare',
    'INSTRUMENTATION_STATUS_CODE: '+code,''].join('\n');
  const end='INSTRUMENTATION_CODE: -1\n';
  const ok=event(1)+event(0)+end;
  assert.equal(check(ok).status,'passed');
  for(const code of [-1,-2,-3,-4])assert.equal(check(event(1)+event(code)+end).status,'failed');
  for(const bad of [ok.replace('BillTest','SomeTest'),ok+ok,event(1)+end,ok.replace(end,''),'INSTRUMENTATION_RESULT: shortMsg=crash\n'+ok])
    assert.throws(()=>check(bad));
});

test('e2e example uses a fresh report and only selected attempts',async t=>{
  const {root,write}=fixture(t);
  const {default:run}=await import('./recipes/e2e.mjs');
  const cwd=process.cwd();
  process.chdir(root);
  t.after(()=>process.chdir(cwd));
  fs.mkdirSync('node_modules/.bin',{recursive:true});
  write('node_modules/.bin/e2e','#!/bin/sh\nexit 0\n');
  fs.chmodSync('node_modules/.bin/e2e',0o755);
  const args={test:{name:'read share',path:'tests/bill.e2e.ts'},options:{target:'web'},artifacts:root};
  const attempt={status:'passed',steps:[{kind:'assertion',api:'expect.toBeVisible',label:'share',status:'passed'}],artifacts:[]};
  const row={kind:'test',selected:true,file:args.test.path,titlePath:[args.test.name],targetId:'web',attempts:[attempt],status:'passed'};
  const check=results=>{
    write('report.json',JSON.stringify({schemaVersion:'report-1',run:{status:'passed',exitCode:0,errors:[],results}}));
    return run(args);
  };
  assert.throws(()=>run(args));
  assert.deepEqual(check([row,{selected:false}]).observations,[{name:'expect.toBeVisible share',status:'passed'}]);
  for(const bad of [[],[row,row],[{...row,attempts:[attempt,attempt]}],[{...row,targetId:'ios'}],[{...row,status:'skipped'}]])
    assert.throws(()=>check(bad));
});
