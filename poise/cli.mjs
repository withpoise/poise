#!/usr/bin/env node
import fs from 'node:fs';
import {join,resolve} from 'node:path';
import {randomUUID} from 'node:crypto';
import {inspect,example} from './inspect.mjs';
import {showDocument,renderDocument,showUsage} from './show.mjs';
import {linkScreen,queryScreens,printScreens,screenUsage} from './screens.mjs';
import {runChecks} from './runner.mjs';
import {reconcile,print} from './reconcile.mjs';
import {directory,gitTree} from './sources.mjs';
import {initProject,linkRule,linkUsage,beginRun} from './project.mjs';
import {verifier,verifyStele} from './stele-bridge.mjs';

const pkg=JSON.parse(fs.readFileSync(new URL('./package.json',import.meta.url)));
const usage=`Poise ${pkg.version} · trace rules to code and tests

  poise init [PATH] [--ci]                Set up an existing project, optionally with GitHub Actions
  ${linkUsage}
  ${showUsage}
  ${screenUsage}
  poise doctor                           Check Node and the installed verifier
  poise init --example hotel [PATH]       Create a working rule in an ADR
  poise init --example anchors [PATH]     Try a movable Markdown rule ID
  poise init --example journeys [PATH]    Explore screen links across two journeys
  poise inspect [ROOT ...]                Resolve links without running tests
  poise check [ROOT ...]                  Run rule checks and journeys in a trusted project
  poise check [ROOT] --save               Keep local evidence for poise show --rule ID --last
  poise check [ROOT] --base REF           Also review changes since a trusted commit
  poise reconcile ROOT --base REF         Compare against a Git commit
  poise reconcile ROOT --base-dir PATH    Compare against a local directory

Example from your project root
  poise link docs/policy.md:3 --code src/bill.mts#splitBill --test "tests/bill.test.mts#splits a bill"

The line selects a paragraph. Poise adds a short Markdown ID and stores the links in .poise.
Repeat --code or --test for additional targets. Omit the selector for a single export or test.
Supports named exported functions and classes, node:test and project-installed Vitest.
Inspect and check use the current project by default. Add --json for structured output.
Exit 0 for success, 1 for a failed check or review, 2 for invalid input.
`;

function initialise(params){
  if(params[0]!=='--example'||!['hotel','anchors','journeys'].includes(params[1])||params.length>3)
    throw Error('Usage: poise init --example hotel|anchors|journeys [PATH]');
  const root=resolve(params[2]??'.');
  fs.mkdirSync(root,{recursive:true});
  const folders=['.poise','docs','src','tests'];
  const conflict=fs.readdirSync(root).find(f=>folders.includes(f.toLowerCase()));
  if(conflict)throw Error('Already exists: '+conflict+'. Choose a new directory for the example.');
  const template=join(example,params[1]);
  inspect([template]);
  for(const name of folders){
    const dest=join(root,name);
    fs.mkdirSync(dest);
    for(const entry of fs.readdirSync(join(template,name))){
      fs.cpSync(join(template,name,entry),join(dest,entry),{recursive:true,force:false,errorOnExist:true});
    }
  }
  const repo=params[1]+'_'+randomUUID();
  fs.writeFileSync(join(root,'.poise/config.json'),JSON.stringify({format:1,repo},null,2)+'\n');
  inspect([root]);
  return {root,repo};
}

function summarize(graph,runs){
  const passed=new Set(runs.filter(r=>r.passed).map(r=>r.key));
  const count=items=>({passed:items.filter(i=>passed.has(i.key)).length,total:items.length});
  return {ruleChecks:count(graph.checks),journeys:count(graph.journeys)};
}

// Suggest a rule related to the failure without attributing a whole journey
// failure to the individual step or to its rule.
function suggestedRule({graph,runs,review}){
  const failed=new Set(runs.filter(run=>!run.passed).map(run=>run.key));
  const check=graph.checks.find(c=>failed.has(c.key));
  if(check)return check.rule;
  if(review?.length)return review[0];
  const journey=graph.journeys.find(j=>failed.has(j.key));
  if(journey){
    const steps=new Set(journey.steps);
    const link=graph.edges.find(([id,rel])=>rel==='covers'&&steps.has(id));
    return graph.checks.find(c=>c.key===link?.[2])?.rule;
  }
  return graph.rules[0]?.key;
}

function report(graph,runs,summary){
  const results=new Map(runs?.map(r=>[r.key,r]));
  const location=key=>{
    const loc=graph.locations[key];
    return loc?[loc.path&&loc.path+(loc.line?':'+loc.line:''),loc.name].filter(Boolean).join(' · '):key;
  };
  function line(label,key){
    const result=results.get(key);
    console.log('  '+(result?(result.passed?'✓ ':'× '):'')+label+' · '+location(key));
    if(result&&!result.passed) console.log('    '+result.detail);
  }
  for(const rule of graph.rules){
    console.log('\n'+location(rule.key)+'\n'+rule.text);
    if(rule.inline)console.log('  ID · '+rule.key.split('/').at(-1)+(rule.review?' · Wording changed. Review required.':' · Wording unchanged'));
    for(const [from,rel,to] of graph.edges){
      if(to===rule.key&&rel==='groups')line('Feature',from);
      if(to===rule.key&&rel==='implements')line('Code',from);
      if(to===rule.key&&rel==='verifies')line('Test',from);
      if(from===rule.key&&rel==='references')line('Context',to);
    }
  }
  if(graph.journeys.length)console.log('\nJourneys');
  for(const j of graph.journeys)line(j.name,j.key);
  if(summary){
    const {ruleChecks,journeys}=summary;
    console.log('\n'+ruleChecks.passed+'/'+ruleChecks.total+(journeys.total?' rule checks passed':' checks passed'));
    if(journeys.total)console.log(journeys.passed+'/'+journeys.total+' journeys passed');
  }
}

const args=process.argv.slice(2);
const json=args.includes('--json');
const [command,...params]=args.filter(a=>a!=='--json');
const output=data=>console.log(JSON.stringify(data,null,2));
try {
  if(command==='--version')json?output({version:pkg.version}):console.log(pkg.version);
  else if(command==='doctor'){
    const {version,platform,bundled}=verifier();
    const info={version:pkg.version,node:process.version,platform,verifier:version,bundled};
    if(json)output(info);
    else console.log('Poise '+pkg.version+' · Node '+process.version+' · '+platform+'\n✓ Matching '+(bundled?'bundled':'development')+' verifier '+version);
  }
  else if(command==='show'){
    const view=showDocument(params,{json});
    if(json)output(view);else console.log(renderDocument(view,{markdown:params.includes('--markdown'),expand:params.includes('--expand')}));
  }
  else if(command==='screen'){
    const screen=linkScreen(params);
    if(json)output(screen);
    else console.log((screen.dryRun?'Would save ':screen.unchanged?'Already linked ':'Saved ')+screen.file);
  }
  else if(command==='screens'){
    const view=queryScreens(params);
    if(json)output(view);else printScreens(view);
  }
  else if(command==='link'){
    const link=linkRule(params);
    if(json)output(link);
    else{
      console.log((link.unchanged?'Already linked':link.dryRun?'Would link':'Linked')+' '+link.id+' · '+link.path+':'+link.line);
      for(const code of link.codes)console.log('  Code · '+code);
      for(const test of link.tests)console.log('  Test · '+test);
      if(link.sidecar)console.log('  Links · '+link.sidecar+(link.markerAdded?'\n  Markdown · <!--p:'+link.id+'-->':''));
      console.log(link.dryRun?'Dry run. No files changed.':'Run poise check to execute the linked test.');
    }
  }
  else if(command==='init'){
    const sample=params[0]==='--example';
    const created=sample?initialise(params):initProject(params);
    if(json)output(created);
    else if(sample)console.log('Created the '+params[1]+' example in '+created.root+'\nRun poise check in that directory.');
    else{
      console.log('Poise ready in '+created.root+'\n'+(created.created.length?'Created '+created.created.join(', '):'Existing configuration preserved.'));
      if(created.ci)console.log('CI needs a committed npm lockfile and access to the same Poise package.');
      console.log('From the project root, run '+linkUsage);
    }
  }else if(command==='inspect'||command==='check'){
    const stele=command==='check' && params.includes('--stele');
    if(stele)params.splice(params.indexOf('--stele'),1);
    const save=command==='check' && params.includes('--save');
    if(save)params.splice(params.indexOf('--save'),1);
    let ref;
    if(command==='check'&&params.includes('--base')){
      const position=params.indexOf('--base');
      if(position>1||params.length!==position+2||!params[position+1])
        throw Error('Usage: poise check [ROOT] --base REF');
      ref=params.splice(position)[1];
    }
    const paths=params.length?params:['.'];
    if(!params.length&&!fs.existsSync('.poise/config.json')){
      throw Error('No Poise project here. Run poise init first, or poise init --example anchors in a new directory.');
    }
    if(save && (paths.length!==1 || paths[0].startsWith('-')))throw Error('Use --save with one project root.');
    const finish=save?beginRun(paths[0]):null;
    const base=ref?gitTree(paths[0],ref):null;
    const engine=command==='check'?verifier():null;
    const result=command==='inspect'?inspect(paths):runChecks(paths,{includeGraph:true});
    if(engine)result.summary=summarize(result.graph,result.runs);
    if(engine && (stele || paths.length===1)){
      const verified=verifyStele(result,engine);
      result.verifier={version:engine.version,verdicts:verified.verdicts,diagnostics:verified.diagnostics};
      if(stele)result.stele=result.verifier;
      if(verified.verdict!=='pass')result.passed=false;
      if(!json){
        console.log('Poise '+engine.version+' · rule linkage '+verified.verdicts.linkage+' · rule execution '+verified.verdicts.execution);
        for(const issue of verified.diagnostics)console.log('  '+issue.message);
      }
    }else if(engine){
      result.verifier={skipped:'Multiple repositories use the experimental Node runner.'};
      if(!json)console.log(result.verifier.skipped);
    }
    if(base){
      result.comparison=reconcile(base,directory(paths[0]));
      if(result.comparison.review)result.passed=false;
    }
    if(finish)finish(result);
    if(json)output(result);
    else report(result.graph??result,result.runs,result.summary);
    if(finish&&!json){
      const key=suggestedRule(result);
      if(key)console.log('Saved locally. From the project root run poise show --rule '+key.split('/').at(-1)+' --last');
    }
    if(!json&&result.comparison)print(result.comparison);
    if(!json&&result.passed===false)console.log(result.review?.length||result.comparison?.review?'Review required.':'Check failed.');
    if(!json&&command==='inspect'&&!result.rules.length)console.log('No rules yet. Run '+linkUsage);
    if(result.passed===false)process.exitCode=1;
  }else if(command==='reconcile'){
    const [root,opt,ref]=params;
    if(!ref||!['--base','--base-dir'].includes(opt))throw Error(usage);
    const result=reconcile(opt==='--base'?gitTree(root,ref):directory(ref),directory(root));
    if(json)output(result);else print(result);
    if(result.review)process.exitCode=1;
  }else{
    console.log(usage);
    if(command&&!['-h','--help','help'].includes(command))process.exitCode=2;
  }
}catch(e){
  console.error(json?JSON.stringify({error:e.message}):'Poise · '+e.message);
  process.exitCode=2;
}
