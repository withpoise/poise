// Frozen JavaScript reference for parity tests. Excluded from the package.
import {coverageChanges} from './coverage.mjs';
import {evidenceMatch,isCurrent,observationKey} from './evidence.mjs';
function canonical(value) {
  return JSON.stringify(value,(_,v)=>v && typeof v==='object' && !Array.isArray(v)
    ?Object.fromEntries(Object.keys(v).sort().map(k=>[k,v[k]])):v);
}
// Selection is stricter than displaying history. Check every individual key
// even on an exact checkout, and never skip a failed or incomplete attempt.
export function affectedPlan(graph,saved){
  if(!graph.evidenceKeys)throw Error('Use --affected with one project without imports.');
  const items=[...graph.checks,...graph.journeys];
  if(!items.length)throw Error('No linked checks available.');
  const valid=saved && evidenceMatch(saved,graph) && saved.evidenceKeys?.version===1 &&
    saved.evidenceKeys.context===graph.evidenceKeys.context && saved.evidenceKeys.entries;
  const previous=new Map();
  if(valid)for(const row of saved.runs){
    if(typeof row?.key==='string')previous.set(row.key,previous.has(row.key)?null:row);
  }
  const coverage=coverageChanges(graph,saved);
  const current=key=>isCurrent('scoped',saved,graph,key,coverage);
  function reusable({key,test,outcomes=[]}){
    const row=previous.get(key);
    if(!row || row.name!==test.name || row.passed!==true || !current(key))return false;
    const observed=row.outcomes??[];
    if(!Array.isArray(observed)||observed.length!==outcomes.length)return false;
    return outcomes.every(o=>{
      const hits=observed.filter(hit=>hit?.id===o.id);
      return !o.review && hits.length===1 && hits[0].status==='passed' && hits[0].observed===o.occurrences &&
        o.rules.every(rule=>current(observationKey(key,o.id,rule)));
    });
  }
  // Two links to one test must never disagree about which attempt counts.
  const selector=({test})=>canonical([test.runner,test.path,test.suite??[],test.name]);
  const affected=new Set(items.filter(item=>!reusable(item)).map(selector));
  const run=[],reuse=[],rows=[];
  for(const item of items){
    if(affected.has(selector(item)))run.push(item.key);
    else{
      reuse.push(item.key);
      const row=previous.get(item.key);
      rows.push({...row,reusedFrom:row.reusedFrom??saved.id});
    }
  }
  return {selection:{run,reuse,...(coverage?{coverage}:{})},rows};
}
