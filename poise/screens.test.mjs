import {test} from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {spawnSync} from 'node:child_process';
import {fileURLToPath} from 'node:url';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {inspect,inspectSources,example} from './inspect.mjs';
import {directory} from './sources.mjs';
import {linkScreen,queryScreens} from './screens.mjs';

const cli=fileURLToPath(new URL('./cli.mjs',import.meta.url));
function fixture(t){
  const root=fs.mkdtempSync(join(tmpdir(),'poise-screens-'));
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  fs.cpSync(join(example,'journeys'),root,{recursive:true});
  const run=(status,...args)=>{
    const p=spawnSync(process.execPath,[cli,...args,'--json'],{encoding:'utf8',cwd:root,env:{...process.env,NODE_TEST_CONTEXT:undefined}});
    assert.equal(p.status,status,p.stderr+p.stdout);
    return JSON.parse(p.stdout||p.stderr);
  };
  return {root,run,query:(...args)=>queryScreens([root,...args]),link:(...args)=>linkScreen(args,root)};
}

test('one screen has many journeys and one journey can visit multiple screens',t=>{
  const {root,query}=fixture(t);
  const graph=inspect([root]);
  assert.ok(graph.edges.some(e=>e.join(' ')==='trips/trip contains trips/bill'));
  assert.equal(graph.edges.filter(([a,b,c])=>a==='trips/open_message'&&b==='visits'&&c==='trips/bill').length,1);
  const [bill]=query('--screen','bill','--platform','web').screens;
  assert.deepEqual(bill.path.map(s=>s.name),['Trip overview','Bill details']);
  assert.deepEqual(bill.visits.map(v=>v.journey),['trips/share','trips/share','trips/history']);
  const result=query('--screen','trips/trip','--feature','chat','--rule','own_share','--journey','share','--platform','ios');
  assert.deepEqual(result.screens.map(s=>s.key),['trips/bill','trips/conversation']);
  assert.equal(result.screens[0].visits.length,1);
  const v=result.screens[0].visits[0];
  assert.equal(v.position,2);
  assert.equal(v.source.line,7);
  assert.deepEqual(v.features,['trips/chat']);
  assert.equal(v.seconds,null);
  assert.deepEqual(query('--platform','android').screens,[]);
  assert.throws(()=>query('--journey','bogus'),/Unknown journey/);
  assert.deepEqual(inspectSources([directory(root)]),graph);
});

test('screen edits validate before writing and preserve existing links',t=>{
  const {root,link,query,run}=fixture(t);
  const args=['receipt','--name','Receipt','--parent','bill','--design','https://example.com/design','--platform','web','--step','open_message'];
  const file=join(root,'.poise/screens/receipt.json');
  assert.ok(run(0,'screen',...args,'--dry-run').dryRun);
  assert.ok(!fs.existsSync(file));
  assert.equal(run(0,'screen',...args).unchanged,false);
  assert.equal(link(...args).unchanged,true);
  assert.equal(query('--screen','bill').screens.length,2);
  const before=inspect([root]);
  for(const [args,msg] of [
    [['receipt','--name','Other'],/Conflicting/],
    [['receipt','--step','missing','--platform','web'],/unresolved missing/],
    [['trip','--parent','receipt'],/cycle/],
    [['receipt','--step','reader','--platform','web'],/unresolved reader/],
    [['../escape','--name','Other'],/poise screen/],
    [['receipt','--platform','ios'],/together/],
    [['new','--name','Other','--parent','absent'],/unresolved absent/]
  ])assert.throws(()=>link(...args),msg);
  assert.deepEqual(inspect([root]),before);
  link('receipt','--step','open_message','--platform','android');
  assert.notDeepEqual(inspect([root]).snapshots,before.snapshots);
  assert.equal(query('--screen','receipt').screens[0].visits.length,2);
  assert.ok(run(0,'check').passed);
});

test('design links preserve provider URLs and display once per screen without loading a frame',t=>{
  const {root,link,query}=fixture(t);
  for(const [id,url,label] of [
    ['bill','https://www.figma.com/design/EXAMPLE/Trip?node-id=12-34&mode=design#bill','Figma'],
    ['conversation','https://app.paper.design/file/EXAMPLE/p-1?node=2-1#thread','Paper'],
    ['trip','https://figma.com.example.org/trip','Design']
  ]){
    const args=[id,'--design',url];
    link(...args,'--dry-run');
    assert.equal(query('--screen',id).screens[0].design,null);
    link(...args);
    assert.ok(link(...args).unchanged);
    assert.equal(query('--screen',id).screens[0].design,url);
    const p=spawnSync(process.execPath,[cli,'screens','--screen',id],{cwd:root,encoding:'utf8'});
    assert.equal(p.status,0,p.stderr);
    assert.equal(p.stdout.split(label+' · '+url).length,2);
  }
  assert.throws(()=>link('bill','--design','https://example.com/new'),/Conflicting design/);
  for(const invalid of ['https://#missing-host','https://user:pass@example.org/file','https://example.org:bad']){
    assert.throws(()=>link('other','--name','Other','--design',invalid),/HTTPS design URL/);
    assert.ok(!fs.existsSync(join(root,'.poise/screens/other.json')));
  }
});

test('recording cues only bind to the matching journey, platform and project snapshot',t=>{
  const {root,query,link}=fixture(t);
  const file=join(root,'run.json');
  const run={schema:1,journey:'trips/share',snapshots:query().snapshots,platform:'web',playback:{t:{split:0,opened:4.12,end:10}}};
  const save=()=>fs.writeFileSync(file,JSON.stringify(run));
  save();
  const read=()=>query('--run',file,'--platform','web');
  assert.equal(read().recording.current,true);
  assert.deepEqual(read().screens[0].visits.map(v=>v.seconds),[0,4.12,null]);
  assert.throws(()=>query('--run',file,'--platform','ios'),/matching/);
  run.playback.t.opened=42;save();assert.throws(read,/Invalid recording/);
  run.playback.t.opened=4.12;save();
  const key=query().evidenceKey;
  fs.renameSync(join(root,'.poise/links/trips.json'),join(root,'.poise/links/bills.json'));
  assert.equal(read().recording.current,false);
  run.evidenceKey=key;save();
  assert.equal(read().recording.current,true);
  assert.deepEqual(read().screens[0].visits.map(v=>v.seconds),[0,4.12,null]);
  link('bill','--step','open_previous','--platform','ios');
  assert.equal(read().recording.current,false);
  assert.ok(read().screens[0].visits.every(v=>v.seconds===null));
});

test('recording cues follow only the rules used by that journey',t=>{
  const {root,query}=fixture(t);
  const {snapshots,evidenceKey,evidenceKeys}=query();
  const file=join(root,'run.json');
  const doc=join(root,'docs/trips.md');
  fs.writeFileSync(doc,fs.readFileSync(doc,'utf8').replace('organiser','payer'));
  const current=journey=>{
    fs.writeFileSync(file,JSON.stringify({schema:1,journey,snapshots,evidenceKey,evidenceKeys,playback:{t:{}}}));
    return query('--run',file,'--platform','web').recording.current;
  };
  assert.equal(current('trips/share'),false);
  assert.equal(current('trips/history'),true);
});

test('invalid declarations block checks and linked screens never override rule verification',t=>{
  const {root,run}=fixture(t);
  const file=join(root,'.poise/screens/bill.json'),data=JSON.parse(fs.readFileSync(file));
  const result=run(0,'check');
  assert.equal(result.verifier.verdicts.linkage,'pass');
  assert.deepEqual(result.summary,{ruleChecks:{passed:2,total:2},journeys:{passed:2,total:2}});
  const path=join(root,'.poise/links/trips.json'),links=JSON.parse(fs.readFileSync(path));
  links.implements.pop();
  fs.writeFileSync(path,JSON.stringify(links));
  const broken=run(1,'check');
  assert.equal(broken.verifier.verdicts.linkage,'fail');
  assert.equal(broken.summary.journeys.passed,2);
  data.visits.push({...data.visits[0],cue:'changed'});
  fs.writeFileSync(file,JSON.stringify(data));
  assert.match(run(2,'check').error,/duplicate screen visit/);
});

test('old journeys still work and screen queries follow imported feature groups',t=>{
  const root=fs.mkdtempSync(join(tmpdir(),'poise-cross-'));
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  fs.cpSync(join(example,'api'),root,{recursive:true});
  const product=join(example,'product');
  assert.deepEqual(queryScreens([root,product]).screens,[]);
  fs.mkdirSync(join(root,'.poise/screens'));
  fs.writeFileSync(join(root,'.poise/screens/bill.json'),JSON.stringify({
    id:'bill',name:'Bill',visits:[{step:'step_1',platform:'web'},{step:'step_2',platform:'web'}]
  }));
  const result=queryScreens([root,product,'--feature','repo_product/f_2']);
  assert.deepEqual(result,queryScreens([product,root,'--feature','f_2']));
  assert.equal(result.screens[0].visits[0].rule,'repo_product/r_18');
});

test('the tree includes unvisited screens, parents first, and rule edits require review',t=>{
  const {root,query}=fixture(t);
  const screens=query().screens;
  assert.deepEqual(screens.map(s=>s.key),['trips/trip','trips/bill','trips/conversation']);
  assert.deepEqual(screens[0].visits,[]);
  const path=join(root,'docs/trips.md');
  fs.writeFileSync(path,fs.readFileSync(path,'utf8').replace('trip organiser','payer'));
  const [changed]=query('--rule','rounding').screens;
  assert.equal(changed.visits[0].review,true);
  assert.match(changed.visits[0].text,/payer/);
});
