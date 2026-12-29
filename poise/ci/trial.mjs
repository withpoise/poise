// Run from any directory with Node 24, npm and the supplied archive.
// No source checkout, registry credentials, global packages or Go required.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {join,resolve,basename} from 'node:path';
import {tmpdir} from 'node:os';
import {spawnSync} from 'node:child_process';
import pkg from '../package.json' with {type:'json'};
const archive=resolve(process.argv[2]);
const temp=fs.mkdtempSync(join(tmpdir(),'poise-clean-'));
const local=join(temp,'local'),ci=join(temp,'ci');
const name=basename(archive);
function run(dir,cmd,args,exit=0){
  const p=spawnSync(cmd,args,{cwd:dir,encoding:'utf8',timeout:90000,env:{
    ...process.env,NODE_PATH:undefined,NODE_TEST_CONTEXT:undefined,
    npm_config_cache:join(dir,'.empty-cache'),npm_config_offline:'true',
    npm_config_audit:'false',npm_config_fund:'false',CI:dir===ci?'true':undefined}});
  assert.equal(p.status,exit,[cmd,...args,p.error?.message,p.stdout,p.stderr].join(' '));
  return p.stdout||p.stderr;
}
const poise=(dir,exit,...args)=>JSON.parse(run(dir,'./node_modules/.bin/poise',[...args,'--json'],exit));
const figma='https://www.figma.com/design/EXAMPLE/Trip?node-id=12-34&mode=design#bill';
const doc='docs/policy.md',code='lib/bill.mts',test='test/bill.test.mts';
const text='# Group trip\n\nThe trip organiser covers the extra cent.\n';
const src=`export function splitBill(payer:string, organiser:string){
  const recipient = organiser;
  return Object.fromEntries(['Ari',payer,organiser].map(name=>[name,name===recipient?334:333]));
}
`;
const tests=`import assert from 'node:assert/strict';
import {test} from 'node:test';
import {splitBill} from '../lib/bill.mts';
test('the organiser pays the cent',()=>{
  const bill=splitBill('Maya','Leo');
  assert.equal(bill.Leo,334,'Expected Leo to pay 334 cents. Actual shares '+JSON.stringify(bill));
});
test('unlinked example',()=>assert.fail('Unrelated test should not run'));
`;
function exercise(dir){
  const commands=fs.readFileSync(join(dir,'.github/workflows/poise.yml'),'utf8').match(/(?<=- run: ).+/g);
  assert.deepEqual(commands,['npm ci --include=dev --ignore-scripts','./node_modules/.bin/poise doctor','./node_modules/.bin/poise check --json --full']);
  if(dir===ci)run(dir,'npm',commands[0].split(' ').slice(1));
  const engine=poise(dir,0,'doctor');
  const chat=poise(dir,0,'init','--example','chat','chat');
  assert.equal(poise(dir,0,'inspect','chat').journeys[0].outcomes.length,5);
  assert.ok(chat.repo.startsWith('chat_'));
  poise(dir,2,'init','--example','chat','chat');
  assert.equal(engine.version,engine.verifier);
  assert.equal(engine.bundled,true);
  assert.equal(run(dir,'./node_modules/.bin/poise',['doctor']).includes('Matching bundled verifier'),true);
  const screenView=poise(dir,0,'screens','trips','--screen','bill','--platform','web');
  assert.equal(screenView.screens.length,1);
  assert.equal(new Set(screenView.screens[0].visits.map(v=>v.journey)).size,2);
  assert.ok(screenView.screens[0].visits.every(v=>v.seconds===null));
  assert.equal(screenView.screens[0].design,figma);
  const tripsDir=join(dir,'trips'),cli='../node_modules/.bin/poise';
  assert.ok(run(tripsDir,cli,['screens','--rule','own_share']).includes('Figma · '+figma));
  const review=run(tripsDir,cli,['show','--rule','own_share','--markdown']);
  assert.ok(review.includes('[Bill details]('+figma+')'));
  const trips=poise(dir,0,'check','trips');
  assert.equal(trips.engine,'go');
  const change=(exit,...args)=>JSON.parse(run(tripsDir,cli,[...args,'--json'],exit));
  for(const [id,after] of [['payer','The payer covers the extra cent.'],['host','The host pays the difference.']])
    change(0,'change','open',id,'--title',id,'--rule','rounding','--text',after);
  assert.equal(change(1,'changes','--check').overlaps.length,1);
  change(0,'change','resolve','payer','host','--as','agreed','--title','Rounding',
    '--rule','rounding','--text','The host covers the extra cent.');
  assert.equal(change(0,'changes','--check').changes.length,1);
  assert.equal(change(0,'change','apply','agreed').documents.length,1);
  assert.deepEqual(change(1,'check','--save').review,[trips.graph.rules.find(r=>r.key.endsWith('/rounding')).key]);
  assert.equal(change(1,'review','agreed','--last').state,'review required');
  assert.deepEqual(trips.summary,{ruleChecks:{passed:2,total:2},journeys:{passed:2,total:2}});
  assert.equal(trips.verifier.verdicts.overall,'pass');
  const check=status=>JSON.parse(run(dir,'./node_modules/.bin/poise',commands[2].split(' ').slice(1),status));
  const pass=check(0);
  assert.equal(pass.engine,'go');
  assert.equal(pass.verifier.verdicts.overall,'pass');
  assert.equal(pass.runs.length,1);
  fs.writeFileSync(join(dir,code),src.replace('recipient = organiser','recipient = payer'));
  const failed=poise(dir,1,'check','--full','--save');
  const view=poise(dir,0,'show','--rule',failed.graph.rules[0].key,'--last');
  assert.equal(view.overall,false);
  const expanded=run(dir,'./node_modules/.bin/poise',['show',doc,'--expand','--last']);
  assert.match(expanded,/Test failure · Expected Leo.*"Maya":334/);
  assert.match(view.rules[0].checks[0].failure,/Expected Leo.*"Maya":334/);
  assert.equal(failed.verifier.verdicts.execution,'failed');
  assert.match(failed.runs[0].detail,/Expected Leo.*"Maya":334/);
  fs.writeFileSync(join(dir,code),src);
  assert.deepEqual(check(0),pass);
  const marked=fs.readFileSync(join(dir,doc),'utf8');
  fs.writeFileSync(join(dir,doc),marked.replace('trip organiser','payer'));
  const changed=check(1);
  assert.equal(changed.runs[0].passed,true);
  assert.deepEqual(changed.review,[pass.graph.rules[0].key]);
  fs.writeFileSync(join(dir,doc),text);
  assert.match(check(2).error,/Missing rule ID/);
  fs.writeFileSync(join(dir,doc),marked);
  // A third-party runner should only need the installed CLI and a module.
  const sandbox=join(dir,'runner-demo');
  fs.mkdirSync(sandbox);
  const demo=(...args)=>JSON.parse(run(sandbox,'../node_modules/.bin/poise',[...args,'--json']));
  for(const name of ['android','e2e']){
    const guide=demo('adapter','guide',name);
    assert.equal(guide.version,1);
    assert.equal(guide.example.name,name);
    assert.match(guide.example.source,/export default/);
    assert.deepEqual(guide.resultSchema.required,['status']);
  }
  demo('init');
  demo('adapter','add','cypress');
  demo('adapter','add','xcuitest','--scheme','App','--destination','platform=iOS Simulator,name=iPhone');
  demo('adapter','create','sample');
  fs.writeFileSync(join(sandbox,'case.txt'),'expected');
  fs.writeFileSync(join(sandbox,'.poise/adapters/sample.mjs'),`
    import fs from 'node:fs';
    export default ({test})=>({status:fs.readFileSync(test.path,'utf8')===test.name?'passed':'failed'});
  `);
  demo('journey','add','read','--runner','sample','--test','case.txt#expected');
  assert.equal(demo('check','--save').summary.journeys.passed,1);
  fs.writeFileSync(join(sandbox,'case.txt'),'wrong');
  const bad=JSON.parse(run(sandbox,'../node_modules/.bin/poise',['check','--json'],1));
  assert.equal(bad.summary.journeys.passed,0);
  fs.appendFileSync(join(dir,'node_modules/@withpoise/cli/native',engine.platform),'corrupt');
  assert.match(check(2).error,/damaged Poise verifier/);
  console.log(basename(dir),engine.platform,engine.version,'pass → wrong guest caught → repaired → edited wording flagged → missing ID blocked → damaged verifier rejected');
  return {pass,failed,changed,screenView,trips};
}
try{
  fs.mkdirSync(local);
  for(const [path,body] of [[doc,text],[code,src],[test,tests],['package.json','{"name":"existing-app","private":true}']]){
    fs.mkdirSync(join(local,path,'..'),{recursive:true});
    fs.writeFileSync(join(local,path),body);
  }
  fs.copyFileSync(archive,join(local,name));
  run(local,'npm',['install','--save-dev','--ignore-scripts','./'+name]);
  const installed=JSON.parse(fs.readFileSync(join(local,'node_modules/@withpoise/cli/package.json')));
  assert.equal(installed.name,'@withpoise/cli');
  assert.equal(installed.version,pkg.version);
  assert.equal(name,'withpoise-cli-'+pkg.version+'.tgz');
  assert.equal(installed.private,undefined);
  assert.equal(installed.publishConfig.tag,'next');
  assert.equal(installed.publishConfig.access,'public');
  assert.equal(installed.license,'MIT');
  assert.ok(fs.existsSync(join(local,'node_modules/@withpoise/cli/LICENSE')));
  poise(local,0,'init','--ci');
  poise(local,0,'init','--example','journeys','trips');
  run(join(local,'trips'),'../node_modules/.bin/poise',['screen','bill','--design',figma]);
  run(join(local,'trips'),'../node_modules/.bin/poise',['screen','receipt','--name','Receipt','--parent','trip',
    '--platform','web','--step','open_message']);
  assert.ok(fs.existsSync(join(local,'trips/.poise/screens/receipt.json')));
  const args=['link',doc+':3','--id','rounding','--code',code+'#splitBill','--test',test+'#the organiser pays the cent'];
  const preview=poise(local,0,...args,'--dry-run');
  assert.equal(fs.readFileSync(join(local,doc),'utf8'),text);
  const link=poise(local,0,...args);
  assert.equal(link.id,'rounding');
  assert.equal(link.sidecar,preview.sidecar);
  assert.equal(poise(local,0,...args).unchanged,true);
  assert.equal(poise(local,0,'inspect').rules[0].text,text.split('\n')[2]);
  assert.equal(fs.readFileSync(join(local,code),'utf8'),src);
  assert.equal(fs.readFileSync(join(local,test),'utf8'),tests);
  assert.ok(fs.existsSync(join(local,link.sidecar)));
  fs.cpSync(local,ci,{recursive:true,filter:f=>!['node_modules','.empty-cache'].includes(basename(f))});
  assert.deepEqual(exercise(local),exercise(ci));
  console.log('Identical local and fresh CI install results.');
}finally{fs.rmSync(temp,{recursive:true,force:true});}
