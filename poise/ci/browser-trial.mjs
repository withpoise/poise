// Run the published shape of the CLI and its example in a fresh consumer project.
// Usage: node ci/browser-trial.mjs dist/withpoise-cli-VERSION.tgz 1.63.0 [--with-deps]
import assert from 'node:assert/strict';
import {execFileSync,spawnSync} from 'node:child_process';
import fs from 'node:fs';
import {tmpdir} from 'node:os';
import {basename,join,resolve} from 'node:path';

const [file,version,deps,...rest]=process.argv.slice(2);
assert.ok(file && /^\d+\.\d+\.\d+$/.test(version) && (!deps || deps==='--with-deps') && !rest.length,
  'Supply one CLI archive and one exact Playwright version, optionally with --with-deps');
const archive=resolve(file);
const temp=fs.mkdtempSync(join(tmpdir(),'poise-chromium-'));
const cwd=join(temp,'app'),base=join(temp,'baseline');
const env={...process.env,NODE_PATH:undefined,NODE_TEST_CONTEXT:undefined,PLAYWRIGHT_SKIP_BROWSER_GC:'1',
  PW_TEST_SOURCE_TRANSFORM:undefined,PW_TEST_SOURCE_TRANSFORM_SCOPE:undefined};
const read=path=>fs.readFileSync(join(cwd,path),'utf8');
const write=(path,data)=>fs.writeFileSync(join(cwd,path),data);
const spec='e2e/chat.spec.mjs',journey='.poise/journeys/read_history.json';
function poise(args,exit=0,overrides={}){
  const p=spawnSync('./node_modules/.bin/poise',[...args,'--json'],{
    cwd,env:{...env,...overrides},encoding:'utf8',timeout:120_000
  });
  assert.equal(p.status,exit,[args.join(' '),p.error?.message,p.stderr,p.stdout].join('\n'));
  return JSON.parse(exit===2?p.stderr:p.stdout);
}

let repo;
function check(count,exceptions={},overrides={}){
  const failures=Object.keys(exceptions);
  const journeyFailed=Object.values(exceptions).includes('failed');
  const r=poise(['check','--save'],failures.length?1:0,overrides);
  assert.deepEqual(r.summary,{
    ruleChecks:{passed:3,total:3},
    journeys:{passed:journeyFailed?0:1,total:1},
    outcomes:{passed:count-failures.length,total:count}
  });
  const run=r.runs.find(row=>row.key===repo+'/read_history');
  assert.ok(fs.statSync(r.clips[run.key]).size>0,'Expected a recorded Chromium run');
  for(const id of failures)assert.ok(run.outcomes.some(o=>o.id===id),'Missing outcome '+id);
  for(const {id,status,observed} of run.outcomes){
    assert.equal(status,exceptions[id]??'passed',id);
    assert.equal(observed,status==='incomplete'?0:2,id);
  }
  assert.equal(r.passed,!failures.length);
}

try{
  fs.mkdirSync(cwd);
  write('package.json','{"name":"browser-trial","private":true}');
  const install={cwd,env,timeout:300_000,stdio:'inherit'};
  execFileSync('npm',['install','--ignore-scripts','--no-fund','--no-audit','--no-save',archive,
    '@playwright/test@'+version],install);
  const pkg=JSON.parse(read('node_modules/@withpoise/cli/package.json'));
  assert.equal(basename(archive),'withpoise-cli-'+pkg.version+'.tgz');
  assert.equal(JSON.parse(read('node_modules/@playwright/test/package.json')).version,version);
  execFileSync('./node_modules/.bin/playwright',['install','--only-shell',...(deps?[deps]:[]),'chromium'],install);
  repo=poise(['init','--example','chat']).repo;
  assert.ok(repo.startsWith('chat_'));
  console.log('Poise '+pkg.version+' · Playwright '+version+' · Chromium');
  const design='https://app.paper.design/file/EXAMPLE/p-1?node=2-1#thread';
  poise(['screen','thread','--design',design]);
  check(5);
  const saved=poise(['show','--rule','unread_boundary','--last']);
  const catchUp=saved.rules[0].steps.find(s=>s.step===repo+'/catch_up');
  assert.equal(catchUp.screens[0].design,design);
  assert.ok(fs.statSync(join(cwd,catchUp.recording)).size>0);
  assert.equal(catchUp.outcomes[0].status,'passed');
  console.log('Packaged example passed at both widths with the design and recording linked.');
  const prose=read('docs/chat.md');
  write('docs/chat.md',prose.replace('Show a divider','Always show a divider'));
  const preview=poise(['check','--affected','--dry-run']);
  assert.equal(preview.engine,'go');
  assert.deepEqual(preview.selection.run,[repo+'/divider_state',repo+'/read_history']);
  const edited=poise(['check','--affected'],1);
  assert.equal(edited.engine,'go');
  assert.deepEqual(edited.selection,preview.selection);
  assert.equal(edited.runs.filter(r=>r.reusedFrom).length,2);
  assert.deepEqual(edited.review,[repo+'/unread_boundary']);
  assert.equal(edited.summary.outcomes.passed,5);
  write('docs/chat.md',prose);
  assert.deepEqual(poise(['check','--affected']).selection.run,[]);
  console.log('A wording edit ran one check and one journey. Review remained required.');

  // Add a positive count alongside the existing visibility check. This gives
  // the same matcher two distinct expectations before extracting the helper.
  const visible='await expect(divider).toBeVisible();';
  // Two identical polling expressions at separate locations must both run.
  // The same number of observations from just one location is insufficient.
  const original=read(spec), originalJourney=read(journey);
  const poll='await expect.poll(() => divider.count()).toBe(1);';
  const onePerSite=original.replace(visible,
    'if (width === 1440) '+poll+'\n    '+visible+'\n    if (width === 375) '+poll);
  write(spec,onePerSite);
  const repeated=poise(['outcomes','read_history']).candidates.filter(o=>o.source.includes('expect.poll'));
  assert.equal(repeated.length,2);
  assert.equal(repeated[0].fingerprint,repeated[1].fingerprint);
  const grouped=JSON.parse(originalJourney);
  grouped.steps[0].outcomes.push({id:'grouped_count',name:'One divider at each checkpoint.',
    rules:['unread_boundary'],sourceCount:2,occurrences:2,fingerprint:repeated[0].fingerprint});
  write(journey,JSON.stringify(grouped));
  check(6);
  write(spec,onePerSite.replace('if (width === 1440) '+poll,poll)
    .replace('if (width === 375) '+poll,'if (width === 0) '+poll));
  const missed=poise(['check'],1);
  assert.equal(missed.summary.journeys.passed,1);
  const group=missed.runs.flatMap(r=>r.outcomes??[]).find(o=>o.id==='grouped_count');
  assert.equal(group.observed,2);
  assert.equal(group.status,'incomplete');
  write(spec,original);
  write(journey,originalJourney);
  console.log('Polling required evidence at each declared location.');

  const inline=read(spec).replace(visible,visible+'\n    await expect(divider).toHaveCount(1);');
  write(spec,inline);
  const options=poise(['outcomes','read_history']).candidates;
  const count=options.find(o=>o.source==='expect(divider).toHaveCount(1)' && o.unique);
  assert.ok(count,'Missing initial divider count');
  const data=JSON.parse(read(journey));
  data.steps[0].outcomes.push({id:'one_divider',name:'One divider is present.',rules:['unread_boundary'],
    occurrences:2,fingerprint:count.fingerprint});
  const links=JSON.stringify(data,null,2)+'\n';
  write(journey,links);
  for(const path of ['.poise','playwright.config.mjs','e2e','src','tests','docs']){
    fs.cpSync(join(cwd,path),join(base,path),{recursive:true});
  }
  const helpers=inline.replace(visible,
    'async function seeDivider() { '+visible+' }\n    await seeDivider();')
    .replace('await expect(divider).toHaveCount(1);',
      'async function countDividers(n) { await expect(divider).toHaveCount(n); }\n    await countDividers(1);')
    .replace('await expect(divider).toHaveCount(0);','await countDividers(0);');
  write(spec,helpers);
  const reconcile=['reconcile','--outcomes','--base-dir',base,'--apply'];
  const report=poise(reconcile);
  assert.equal(report.counts.stable,6);
  assert.deepEqual(report.files,[]);
  assert.equal(read(journey),links);
  const mapped=poise(['outcomes','read_history']).candidates.filter(o=>o.helper);
  assert.equal(mapped.length,3);
  assert.equal(mapped.filter(o=>o.helper.shared).length,2);
  check(6);
  console.log('Local and shared parameterised helpers retained all six links.');

  // Only the second call on the second width should fail.
  const page=read('src/chat.mjs');
  write('src/chat.mjs',page.replace("thread.querySelector('hr').remove();",
    "if (innerWidth > 400) thread.querySelector('hr').remove();"));
  check(6,{divider_cleared:'failed'});
  write('src/chat.mjs',page);
  console.log('Stuck divider failed only its own outcome.');

  // An existing source transform leaves the browser green without call-site tags.
  write('existing.cjs','module.exports = () => ({visitor:{}});');
  check(6,{one_divider:'incomplete',divider_cleared:'incomplete'},{
    PW_TEST_SOURCE_TRANSFORM:join(cwd,'existing.cjs'),PW_TEST_SOURCE_TRANSFORM_SCOPE:join(cwd,spec)
  });
  console.log('Missing markers blocked both shared observations.');

  // A changed locator can still satisfy every browser assertion. Require review.
  write(spec,helpers.replace("page.getByRole('separator')","page.locator('hr')"));
  check(6);
  const changed=poise(reconcile,1);
  assert.equal(changed.counts.stable,6);
  assert.equal(changed.journeys[0].review,'test-changed');
  assert.deepEqual(changed.files,[]);
  assert.equal(read(journey),links);
  console.log('Changed locator required review against the original baseline.');

  // One journey supplies two rules. Relevance alone cannot replace the
  // separate receipts test, and a passing journey cannot erase its failure.
  write(spec,helpers);
  const path='.poise/links/chat.json';
  const definitions=JSON.parse(read(path));
  definitions.checks=definitions.checks.filter(row=>row.rule==='receipts');
  write(path,JSON.stringify(definitions));
  const evidence=poise(['check','--save']);
  assert.deepEqual(evidence.summary,{
    ruleChecks:{passed:1,total:1},journeys:{passed:1,total:1},outcomes:{passed:6,total:6}
  });
  assert.equal(evidence.verifier.verdicts.overall,'pass');
  const reading=poise(['show','--rule','reading_position','--last']).rules[0];
  assert.equal(reading.checks.length,0);
  assert.equal(reading.steps.flatMap(step=>step.outcomes).filter(o=>o.status==='passed').length,3);
  write('src/chat.mjs',page.replace('if (sent.has(id)) return false;', 'if (sent.has(id)) return true;'));
  const failed=poise(['check','--save'],1);
  assert.deepEqual(failed.summary.ruleChecks,{passed:0,total:1});
  assert.equal(failed.summary.journeys.passed,1);
  assert.equal(failed.summary.outcomes.passed,6);
  assert.equal(failed.verifier.verdicts.execution,'failed');
  write('src/chat.mjs',page);

  // Exercise both optional helpers from the installed archive. Use the same
  // browser assertion while changing only an unlinked, instrumented handler.
  const config=JSON.parse(read('.poise/config.json'));
  config.adapters.playwright.coverage={roots:['src']};
  write('.poise/config.json',JSON.stringify(config));
  const action='src/action.js';
  write(action,'function jump(){document.querySelector("hr").remove()}');
  write('src/chat.mjs',page.replace("thread.querySelector('hr').remove();","window.jump();"));
  write(spec,`
    import {collectCoverage} from '@withpoise/cli/recipes/playwright-coverage.mjs';
    import {viteCoverage} from '@withpoise/cli/recipes/vite-coverage.mjs';
    import fs from 'node:fs';
    import {resolve} from 'node:path';
    collectCoverage(test);
    const handler=viteCoverage(process.cwd(),['src']).transform(
      fs.readFileSync('src/action.js','utf8'),resolve('src/action.js')).code;
  `+helpers.replace('await page.setContent(chatPage());',`
    await page.goto('data:text/html,ready');
    await page.setContent(chatPage());
    await page.addScriptTag({content:handler});
  `));
  const covered=poise(['check','--save']);
  const id=repo+'/read_history';
  assert.deepEqual(covered.runs.find(r=>r.key===id).coverage.files,[action]);
  const reverse=poise(['coverage','--file',action,'--last']);
  assert.deepEqual(reverse.files[0],{path:action,state:'observed',declaredRules:[],observedBy:[id]});
  assert.equal(reverse.summary.passingOutcome,2);
  assert.equal(reverse.rules.some(r=>r.key===repo+'/receipts'),false);
  assert.equal(poise(['coverage','--rule','unread_boundary','--last']).files.some(f=>f.path===action),true);
  assert.deepEqual(poise(['check','--affected','--dry-run']).selection.run,[]);
  write(action,'function jump(){}');
  assert.equal(poise(['coverage','--file',action,'--last']).files[0].state,'unknown');
  const broken=poise(['check','--affected'],1);
  assert.equal(broken.engine,'go');
  assert.deepEqual(broken.selection.run,[id]);
  assert.deepEqual(broken.selection.coverage.affected,{[id]:[action]});
  assert.equal(broken.runs.find(r=>r.key===id).outcomes.find(o=>o.id==='divider_cleared').status,'failed');
  console.log('Runtime coverage alone selected the journey and caught a broken handler.');
  delete config.adapters.playwright.coverage;
  write('.poise/config.json',JSON.stringify(config));
  write('src/chat.mjs',page);
  write(spec,helpers);
  delete definitions.checks;
  write(path,JSON.stringify(definitions));
  assert.match(poise(['check'],2).error,/No evidence linked to .*\/receipts/);
  console.log('One journey covered two rules. A related rule still needed independent evidence.');
}finally{
  fs.rmSync(temp,{recursive:true,force:true});
}
