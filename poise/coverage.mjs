// Runtime dependencies can add work. They never replace declared inputs,
// certify a rule or let an adapter nominate arbitrary files for Poise to read.
import {sha} from './passages.mjs';

export function coverageInventory(source,config,journeys){
  const targets={};
  for(const journey of journeys){
    const scope=config.adapters?.[journey.test.runner]?.coverage;
    if(scope)targets[config.repo+'/'+journey.id]=[...scope.roots].sort();
  }
  const roots=[...new Set(Object.values(targets).flat())].sort();
  if(!roots.length)return;
  const files=source.coverageFiles(roots);
  // Regrouping journey declarations must not change the coverage baseline.
  return {targets:Object.fromEntries(Object.keys(targets).sort().map(key=>[key,targets[key]])),files};
}

const inside=(path,roots)=>roots.some(dir=>path.startsWith(dir+'/'));
function valid(files,key,inventory){
  return Array.isArray(files)&&files.length>0&&new Set(files).size===files.length&&
    files.every(path=>typeof path==='string' && Object.hasOwn(inventory.files,path)&&inside(path,inventory.targets[key]));
}

// Cover both transports with the same checks. No report from an interrupted
// attempt is allowed to grant reuse to another run.
export function finishCoverage(keys,runs){
  const inventory=keys?.coverage;
  if(!inventory)return keys;
  for(const row of runs){
    if(!Object.hasOwn(inventory.targets,row.key))continue;
    if(!row.passed && !row.coverage)continue;
    if(!valid(row.coverage?.files,row.key,inventory))
      throw Error('Expected non-empty runtime coverage from '+row.key+' within its configured roots.');
    row.coverage.files.sort();
  }
  return {...keys,coverage:{...inventory,digest:checksum(inventory,runs)}};
}

function checksum({targets,files},runs){
  const reports=runs.filter(r=>r&&Object.hasOwn(targets,r.key)).map(r=>[r.key,r.coverage?.files]);
  return sha(JSON.stringify([targets,files,reports]));
}

export function coverageChanges(graph,saved){
  const current=graph.evidenceKeys?.coverage;
  const prior=saved?.evidenceKeys?.coverage;
  if(!current&&!prior)return null;
  const all=reason=>({fallback:reason});
  if(!current||!prior||!Array.isArray(saved.runs)||!prior.files||
    JSON.stringify(prior.targets)!==JSON.stringify(current.targets)||
    prior.digest!==checksum(prior,saved.runs))return all('missing or incompatible coverage baseline');
  const changed=new Set([...Object.keys(current.files),...Object.keys(prior.files)]
    .filter(path=>current.files[path]!==prior.files[path]).sort());
  const unknown=new Set(changed),affected={};
  for(const row of saved.runs){
    if(!row||!Object.hasOwn(current.targets,row.key))continue;
    // A failure before the first hit is still a current failure. Selection
    // always retries it. A later source edit needs the conservative fallback.
    if(!changed.size&&row.passed===false&&!row.coverage)continue;
    const files=row.coverage?.files;
    if(!valid(files,row.key,prior))return all('incomplete coverage baseline');
    const hits=files.filter(path=>changed.has(path));
    if(hits.length)affected[row.key]=hits;
    for(const path of hits)unknown.delete(path);
  }
  if(unknown.size)return {fallback:'unobserved source change',files:[...unknown]};
  return changed.size?{affected}:null;
}
