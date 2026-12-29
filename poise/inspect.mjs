// A deliberately narrow format study. Reads files only. Does not execute a consumer project.
import {evidenceInputs,scopedKeys} from './evidence.mjs';
import {coverageInventory} from './coverage.mjs';
import { directory } from './sources.mjs';
import { markerIndex } from './markers.mjs';
import { indexDocument, selection, sha } from './passages.mjs';
import { createRequire } from 'node:module';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const require = createRequire(import.meta.url);
import {Ajv} from './deps.mjs';
import {parseTargets,indexTargets,locator} from './targets.mjs';
const ajv = new Ajv({allErrors:true});
const validators = Object.fromEntries(['config','links','journey','screen'].map(k => [
  k, ajv.compile(require('./schema/'+k+'.schema.json'))
]));
export const example = fileURLToPath(new URL('./example',import.meta.url));
function ensure(condition, message) { if (!condition) throw Error(message); }

export function readDeclarations(source) {
  const files = new Map(), entities = new Map(), groups = [], journeys = [];
  function read(path) {
    if (!files.has(path)) files.set(path,source.read(path).replaceAll('\r\n','\n'));
    return files.get(path);
  }
  function load(path,type) {
    const data = JSON.parse(read(path));
    const valid = validators[type];
    ensure(valid(data), path+' '+ajv.errorsText(valid.errors));
    return data;
  }
  function add(kind,row) {
    ensure(!entities.has(row.id),'duplicate ID '+row.id);
    entities.set(row.id,{kind,...row});
  }
  const config = load('.poise/config.json','config');
  // A file can be both a document/declaration and a literal runner input.
  const inputs=new Set();
  for(const [name,adapter] of Object.entries(config.adapters??{})){
    if(name!=='playwright'){
      ensure(adapter.module==='.poise/adapters/'+name+'.mjs','Invalid adapter path for '+name);
      inputs.add(adapter.module);
    }
    for(const path of adapter.inputs??[])inputs.add(path);
  }
  for(const path of inputs)read(path);
  for (const [folder,type] of [['links','links'],['journeys','journey'],['screens','screen']]) {
    const dir = '.poise/'+folder;
    if (!source.list('.poise').includes(folder)) continue;
    for (const file of source.list(dir).sort()) {
      if (!file.endsWith('.json')) continue;
      const data = load(dir+'/'+file,type);
      if (type === 'screen') {
        ensure(file===data.id+'.json',dir+'/'+file+' must match screen ID '+data.id);
        add('screens',data);
      } else if (type === 'journey') {
        add('journeys',data);
        journeys.push(data);
        for (const step of data.steps) add('steps',step);
      } else {
        groups.push(data);
        for (const kind of ['documents','rules','features','symbols','checks'])
          for (const row of data[kind] ?? []) add(kind,row);
      }
    }
  }
  return {config,entities,groups,journeys,read,files,inputs};
}

function openRepo(source) {
  const {config,entities,groups,journeys,read,files,inputs}=readDeclarations(source);
  const targets = new Map(), locations=new Map(), candidates=new Map();
  for (const row of entities.values()) {
    if (row.kind === 'documents') read(row.path);
    const target=locator(row);
    if (!target) continue;
    const {path}=target;
    inputs.add(path);
    if(row.kind==='journeys'&&!['node','vitest','playwright'].includes(target.runner)){
      const adapter=config.adapters?.[target.runner];
      ensure(adapter?.version===1,'Unknown journey adapter '+target.runner+'. Run poise adapter list.');
      read(path);
      locations.set(row.id,{path,name:target.name});
      continue;
    }
    if(!targets.has(path)) targets.set(path,indexTargets(parseTargets(path,read(path))));
    const matches=targets.get(path).find(target);
    ensure(matches.length===1,
      (row.test?'test selector':'symbol')+' unresolved '+row.id+' in '+path+' · '+target.name);
    if(matches[0].assertions)candidates.set(row.id,matches[0].assertions);
    locations.set(row.id,{path,line:matches[0].line,name:target.name});
  }
  const coverage=coverageInventory(source,config,journeys);
  const declared=[...files.keys()].sort().map(p=>[p,sha(files.get(p))]);
  const snapshot=sha(JSON.stringify(coverage?[declared,coverage]:declared));
  return {config,entities,groups,journeys,read,snapshot,locations,candidates,inputs,coverage};
}

// Discovery deliberately works while a previously mapped expression needs review.
export function discoverOutcomes(root,id) {
  const repo=openRepo(directory(root));
  const options=repo.candidates.get(id);
  if(!options)throw Error('Choose a Playwright journey ID.');
  const {path,name}=repo.entities.get(id).test;
  return {path,name,candidates:options.map(item=>({...item,
    unique:options.filter(other=>other.fingerprint===item.fingerprint).length===1}))};
}

export function inspect(paths) {
  return inspectSources(paths.map(directory));
}

export function inspectSources(sources) {
  const repos = new Map(), edges=[], rules=[], checks=[], journeys=[], screens=[], locations={};
  const evidence=[];
  let evidenceKeys;
  for(const source of sources) {
    const repo=openRepo(source);
    ensure(!repos.has(repo.config.repo),'duplicate repository ID');
    repos.set(repo.config.repo,repo);
  }
  for (const [id,repo] of repos) {
    const imports = new Map(Object.entries(repo.config.imports??{}));
    ensure(!repo.coverage||repos.size===1&&!imports.size,'Runtime coverage requires a single project without imports.');
    for (const [alias,imp] of imports) {
      ensure(repos.has(imp.repo),'missing import '+alias);
      ensure(repos.get(imp.repo).snapshot===imp.snapshot,'snapshot mismatch '+alias);
    }
    function target(ref,kind) {
      const parts=ref.split('/');
      const owner=parts.length===1?id:imports.get(parts[0])?.repo;
      const row=repos.get(owner)?.entities.get(parts.at(-1));
      ensure(row && (!kind || row.kind===kind),'unresolved '+ref);
      return {key:owner+'/'+row.id,row};
    }
    function edge(from,rel,to) { edges.push([from,rel,to]); }
    const claims=new Set(), indexes=new Map();
    for(const row of repo.entities.values())if(row.kind==='documents'&&!indexes.has(row.path))
      indexes.set(row.path,indexDocument(repo.read(row.path)));
    const markers=markerIndex(repo,indexes);
    for(const row of repo.entities.values()) {
      const key=id+'/'+row.id;
      if(repo.locations.has(row.id))locations[key]=repo.locations.get(row.id);
      if(row.kind==='screens'){
        if(row.design){
          const url=URL.parse(row.design);
          ensure(url && url.protocol==='https:' && !url.username && !url.password &&
            !/[\x00-\x1f\x7f-\x9f\\]/.test(row.design),
            'Expected an HTTPS design URL without embedded credentials for '+key);
        }
        const parent=row.parent?target(row.parent,'screens').key:null;
        if(parent)edge(parent,'contains',key);
        const seen=new Set(), linked=new Set(), visits=[];
        for(const visit of row.visits??[]){
          const step=target(visit.step,'steps').key;
          const pair=step+'@'+visit.platform;
          ensure(!seen.has(pair),'duplicate screen visit '+key+' '+pair);
          seen.add(pair);
          if(!linked.has(step))edge(step,'visits',key);
          linked.add(step);
          visits.push({...visit,step});
        }
        screens.push({key,name:row.name,parent,design:row.design??null,visits});
      }
      if(row.kind==='features')locations[key]={name:row.name};
      if(row.kind==='documents')locations[key]={path:row.path};
      if(row.kind==='rules') {
        if(row.anchor.inline) {
          const hit=markers.get(row.id);
          locations[key]={path:hit.doc.path,line:hit.line,name:row.name};
          rules.push({key,text:hit.text,source:hit.doc.path,inline:true,review:hit.hash!==row.anchor.paragraph});
          edge(id+'/'+hit.doc.id,'defines',key);
          continue;
        }
        const doc=target(row.document,'documents');
        const path=doc.row.path;
        const hits=indexes.get(path).passages.get(row.anchor.paragraph) ?? [];
        ensure(hits.length===1,(hits.length?'ambiguous':'changed or missing')+' passage '+key);
        const {text,start,end}=selection(hits[0],row.anchor);
        locations[key]={path,line:hits[0].line,name:row.name};
        const claim=JSON.stringify([path,row.anchor.paragraph,start,end]);
        ensure(!claims.has(claim),'duplicate passage '+key);
        claims.add(claim);
        rules.push({key,text,source:path});
        edge(doc.key,'defines',key);
      }
      if(row.kind==='features') for(const rule of row.rules) edge(key,'groups',target(rule,'rules').key);
      if(row.kind==='checks') {
        const rule=target(row.rule,'rules').key;
        edge(key,'verifies',rule);
        checks.push({key,rule,required:row.required,test:row.test});
      }
    }
    for(const group of repo.groups) {
      for(const row of group.implements??[]) edge(target(row.symbol,'symbols').key,'implements',target(row.rule,'rules').key);
      for(const row of group.references??[]) edge(target(row.from).key,'references',row.to.startsWith('https://')?row.to:target(row.to).key);
    }
    for(const journey of repo.journeys) {
      const key=id+'/'+journey.id, steps=[], outcomes=[], used=new Set();
      const candidates=repo.candidates.get(journey.id);
      for (const step of journey.steps) {
        const stepKey=id+'/'+step.id;
        locations[stepKey]={name:step.action};
        edge(key,'hasStep',stepKey);
        const rules=step.rules?.map(ref=>target(ref,'rules').key)??[];
        if(step.check){
          const check=target(step.check,'checks');
          edge(stepKey,'covers',check.key);
          rules.push(target(check.row.rule,'rules').key);
        }
        for(const rule of rules)edge(stepKey,'relatesTo',rule);
        for(const o of step.outcomes??[]){
          const external=repo.config.adapters?.[journey.test.runner]?.version===1;
          if(o.sourceCount)ensure(!external && o.sourceCount===o.occurrences,
            'Grouped Playwright assertions require one occurrence per source location.');
          if(external)ensure(o.observation,'Extension outcomes require an observation name.');
          else ensure(candidates && o.fingerprint,'Outcomes require a Playwright journey with a fingerprint or an adapter observation.');
          const selector=o.observation??o.fingerprint;
          ensure(!used.has(selector),'Repeated mapping in '+key+'. List the rules on one outcome.');
          used.add(selector);
          ensure(!outcomes.some(item=>item.id===o.id),'Duplicate outcome '+o.id);
          const linked=o.rules.map(ref=>target(ref,'rules').key);
          ensure(linked.every(rule=>rules.includes(rule)),'Outcome '+o.id+' refers to a rule outside '+stepKey);
          if(external){
            outcomes.push({...o,step:stepKey,rules:linked});
            continue;
          }
          const matches=candidates.filter(item=>item.fingerprint===o.fingerprint);
          const grouped=o.sourceCount && matches.length===o.sourceCount && matches.every(m=>!m.helper);
          const location=grouped?{line:matches[0].line,locations:matches.map(({line,column})=>({line,column}))}:
            !o.sourceCount && matches.length===1?{line:matches[0].line,column:matches[0].column,
            ...(matches[0].helper?.shared?{site:matches[0].helper.line+':'+matches[0].helper.column,testBinding:matches[0].helper.test}:{})}:
            {review:matches.length?'ambiguous':'changed or missing'};
          outcomes.push({...o,step:stepKey,rules:linked,...location});
        }
        steps.push(stepKey);
      }
      journeys.push({key,name:journey.name,steps,test:journey.test,...(outcomes.length?{outcomes}:{})});
    }
    evidence.push(evidenceInputs(repo,indexes,markers));
    if(repos.size===1&&!imports.size)evidenceKeys=scopedKeys(repo,indexes,markers);
  }
  // Parent links form a forest. Journey order may revisit the same screen.
  const parents=new Map(screens.map(s=>[s.key,s.parent])), done=new Set();
  for(const screen of screens){
    const chain=new Set();
    for(let k=screen.key;k&&!done.has(k);k=parents.get(k)){
      ensure(!chain.has(k),'screen parent cycle at '+k);
      chain.add(k);
    }
    for(const k of chain)done.add(k);
  }
  const ordered=xs=>xs.sort((a,b)=>a.key<b.key?-1:a.key>b.key?1:0);
  const snapshots=Object.fromEntries([...repos.keys()].sort().map(id=>[id,repos.get(id).snapshot]));
  edges.sort();
  ensure(new Set(edges.map(e=>JSON.stringify(e))).size===edges.length,'duplicate edge');
  const evidenceKey='v1:'+sha(JSON.stringify(evidence.sort()));
  return {snapshots,evidenceKey,evidenceKeys,rules:ordered(rules),edges,checks:ordered(checks),journeys:ordered(journeys),screens:ordered(screens),locations};
}
if (process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  const paths=process.argv.slice(2);
  console.log(JSON.stringify(inspect(paths.length?paths:[join(example,'product'),join(example,'api')]),null,2));
}
