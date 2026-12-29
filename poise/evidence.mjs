import {sha} from './passages.mjs';
import {coverageChanges} from './coverage.mjs';

// Only saved evidence uses this key. Import pins and in-flight verification
// still require the exact file snapshot. Preserve order inside declarations
// (journey steps, suite names, command arguments, etc.).
function canonical(value) {
  return JSON.stringify(value,(_,v)=>v && typeof v==='object' && !Array.isArray(v)
    ?Object.fromEntries(Object.keys(v).sort().map(k=>[k,v[k]])):v);
}

// Inline paragraph hashes record acceptance, not executable behaviour.
// Always use the actual text for evidence, even while approval is pending.
function behaviour(row,markers){
  const {document,...binding}=row;
  if(row.kind==='rules'&&row.anchor.inline)
    binding.anchor={...row.anchor,paragraph:markers.get(row.id).hash};
  return binding;
}

export function evidenceInputs(repo,indexes,markers){
  const rows=[];
  for(const row of repo.entities.values()){
    if(['features','documents','steps'].includes(row.kind))continue;
    rows.push(canonical(behaviour(row,markers)));
  }
  for(const group of repo.groups){
    for(const kind of ['implements','references'])
      for(const row of group[kind]??[])rows.push(canonical([kind,row]));
  }
  // Include paragraph contents and markers independently of headings, paths
  // and order. Keep duplicates so an unmarked replacement cannot disappear.
  const prose=[];
  for(const {passages} of indexes.values())
    for(const blocks of passages.values())for(const block of blocks)prose.push(block.hash);
  const files=[...repo.inputs].sort().map(path=>[path,sha(repo.read(path))]);
  return sha(canonical([repo.config,rows.sort(),prose.sort(),files,...(repo.coverage?[repo.coverage]:[])]));
}

// A single execution can contain observations for several independent rules.
// Each observation is attributed separately, even if it serves two rules.
export const observationKey=(journey,outcome,rule)=>JSON.stringify([journey,outcome,rule]);

export function scopedKeys(repo,indexes,markers){
  const {entities,config,groups}=repo;
  const prefix=config.repo+'/';
  const hash=value=>sha(canonical(value));
  const files=new Map();
  function file(path){
    if(!files.has(path))files.set(path,sha(repo.read(path)));
    return files.get(path);
  }
  const adapters=new Map();
  for(const [name,adapter] of Object.entries(config.adapters??{})){
    adapters.set(name,hash([adapter,adapter.module&&file(adapter.module),(adapter.inputs??[]).map(file)]));
  }
  const execution=test=>[test,file(test.path),adapters.get(test.runner)];
  const implementations=new Map(),rules=new Map(),linked=new Set(),entries={};
  for(const group of groups)for(const {symbol,rule} of group.implements??[]){
    const target=entities.get(symbol);
    if(!implementations.has(rule))implementations.set(rule,[]);
    implementations.get(rule).push(hash([target,file(target.path)]));
  }
  for(const row of entities.values())if(row.kind==='rules'){
    const binding=behaviour(row,markers);
    const block=row.anchor.inline?markers.get(row.id).block:
      indexes.get(entities.get(row.document).path).passages.get(row.anchor.paragraph)[0];
    linked.add(block);
    rules.set(row.id,hash([binding,block.hash,(implementations.get(row.id)??[]).sort()]));
  }
  // Keep unbound prose in the common context. An unmarked replacement at
  // the old location of a moved rule must still cause a conservative miss.
  const prose=[];
  for(const {passages} of indexes.values())for(const blocks of passages.values())
    for(const block of blocks)if(!linked.has(block))prose.push(block.hash);
  const references=groups.flatMap(g=>g.references??[]).map(canonical).sort();
  const {adapters:ignored,...project}=config;
  const context=hash([project,prose.sort(),references]);
  const screens=new Map();
  for(const row of entities.values()){
    if(row.kind==='checks')entries[prefix+row.id]=hash([row,execution(row.test),rules.get(row.rule)]);
    if(row.kind==='screens')for(const {step} of row.visits??[]){
      if(!screens.has(step))screens.set(step,[]);
      screens.get(step).push(hash(row));
    }
  }
  for(const journey of repo.journeys){
    const key=prefix+journey.id;
    const steps=journey.steps.map(({outcomes,rules,...step})=>[step,(screens.get(step.id)??[]).sort()]);
    const run=hash([key,journey.name,execution(journey.test),steps]);
    const dependencies=[];
    for(const step of journey.steps){
      if(step.check)dependencies.push(entries[prefix+step.check]);
      for(const rule of step.rules??[])dependencies.push(rules.get(rule));
      for(const outcome of step.outcomes??[])for(const rule of outcome.rules){
        const id=observationKey(key,outcome.id,prefix+rule);
        entries[id]=hash([run,step.id,outcome,rules.get(rule)]);
      }
    }
    entries[key]=hash([run,journey,dependencies]);
  }
  return {version:1,context,entries,...(repo.coverage?{coverage:repo.coverage}:{})};
}

export function evidenceMatch(run,graph){
  const repos=Object.keys(graph.snapshots);
  if(!run.snapshots || Object.keys(run.snapshots).length!==repos.length ||
    !repos.every(id=>Object.hasOwn(run.snapshots,id)))return null;
  if(repos.every(id=>run.snapshots[id]===graph.snapshots[id]))return 'exact';
  if(graph.evidenceKey && run.evidenceKey===graph.evidenceKey)return 'equivalent';
  const keys=run.evidenceKeys;
  if(graph.evidenceKeys && keys?.version===1 && keys.context===graph.evidenceKeys.context && keys.entries)return 'scoped';
  return null;
}

export function isCurrent(match,run,graph,key,changes=coverageChanges(graph,run)){
  if(changes?.fallback)return false;
  if(changes?.affected?.[key.startsWith('[')?JSON.parse(key)[0]:key])return false;
  if(match!=='scoped')return Boolean(match);
  const expected=graph.evidenceKeys.entries[key];
  return typeof expected==='string' && expected===run.evidenceKeys.entries[key];
}
