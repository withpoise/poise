import {sha} from './passages.mjs';
import {codePath,parseTargets} from './syntax.mjs';
export {codePath,parseTargets};
export const keyFor = t => JSON.stringify([t.kind,t.path,t.runner,t.suite??[],t.name]);
const groupKey = t => JSON.stringify([t.kind,t.runner,t.fingerprint]);
export function locator(row) {
  if(row.kind==='symbols') return {kind:'symbol',path:row.path,name:row.export};
  if(row.test) return {kind:'test',suite:[],...row.test};
}
export function indexTargets(items) {
  const exact=new Map(), shape=new Map();
  for (const item of items) {
    for (const [table,key] of [[exact,keyFor(item)],[shape,groupKey(item)]]) {
      if(!table.has(key)) table.set(key,[]);
      table.get(key).push(item);
    }
  }
  return {find:t=>exact.get(keyFor(t))??[], similar:t=>shape.get(groupKey(t))??[]};
}

function location({kind,path,line,name,runner,suite}) {return {kind,path,line,name,runner,suite};}
export function compareTarget(previous,current,old,proposed=old) {
  const same=current.find(old);
  const moved=current.similar(old).filter(t=>keyFor(t)!==keyFor(old) &&
    !previous.find(t).some(p=>p.fingerprint===old.fingerprint));
  const result={kind:old.kind,before:location(old),matches:same.map(location),suggestions:moved.map(location)};
  const review=reason=>({...result,status:'review',reason});
  if(keyFor(proposed)!==keyFor(old)) {
    const found=current.find(proposed);
    return {...review('locator-changed'),proposed:found.map(location)};
  }
  if(same.length>1) return review('multiple-targets');
  if(!same.length) return review(moved.length===1?'possible-move':moved.length?'ambiguous-move':'target-missing');
  if(moved.length) return review('competing-copy');
  if(same[0].fingerprint!==old.fingerprint) return review('body-changed');
  return {...result,status:'stable'};
}

function contract(bundle,row) {
  const canonical=ref=>{
    if(!ref.includes('/')) return ref;
    const [alias,id]=ref.split('/');
    return [bundle.config.imports?.[alias]??null,alias,id];
  };
  if(row.kind==='checks') return [canonical(row.rule),row.required];
  if(row.kind==='journeys') return row.steps.map(s=>[s.id,s.check,s.action,
    s.rules?.map(canonical),s.outcomes?.map(o=>[o.id,o.name,o.rules.map(canonical),o.fingerprint,o.observation,o.occurrences,o.sourceCount])]);
  return bundle.groups.flatMap(g=>g.implements??[]).filter(e=>e.symbol===row.id)
    .map(e=>JSON.stringify(canonical(e.rule))).sort();
}

export function compareBindings(baseSource,currentSource,base,current) {
  const ids = [...new Set([...base.entities,...current.entities]
    .filter(([,v])=>locator(v)).map(([id])=>id))].sort();
  if (!ids.length) return [];
  const parsed=new Map();
  function index(source,bundle) {
    const files=new Set(source.codePaths().filter(codePath));
    const items=[];
    for (const path of [...files].sort()) {
      const text=bundle.read(path), key=JSON.stringify([path,sha(text)]);
      if (!parsed.has(key)) parsed.set(key,parseTargets(path,text));
      items.push(...parsed.get(key));
    }
    return indexTargets(items);
  }
  const was=index(baseSource,base), now=index(currentSource,current);
  return ids.map(id=>{
    const key=base.config.repo+'/'+id;
    const a=base.entities.get(id), b=current.entities.get(id);
    const old=a&&locator(a), next=b&&locator(b);
    if (!old) return {key,kind:next.kind,status:'review',reason:'binding-added',matches:now.find(next).map(location)};
    // Extension selectors belong to their runner. Compare their complete
    // declared inputs conservatively, without loading any adapter code.
    const external=(bundle,t)=>bundle.config.adapters?.[t?.runner]?.version===1;
    if(external(base,old)||external(current,next)){
      const inputs=(bundle,t)=>{
        const adapter=bundle.config.adapters[t.runner];
        return [adapter,...[t.path,adapter.module,...adapter.inputs??[]].map(p=>sha(bundle.read(p)))];
      };
      const reason=!next?'binding-removed':keyFor(old)!==keyFor(next)?'locator-changed':
        JSON.stringify(contract(base,a))!==JSON.stringify(contract(current,b))?'obligation-changed':
        JSON.stringify(inputs(base,old))!==JSON.stringify(inputs(current,next))?'body-changed':null;
      return {key,kind:old.kind,before:location(old),matches:next?[location(next)]:[],
        status:reason?'review':'stable',...(reason?{reason}:{})};
    }
    const matches=was.find(old);
    if(matches.length!==1) throw Error('unresolved base target '+key);
    if (!next) return {key,kind:old.kind,status:'review',reason:'binding-removed',before:location(matches[0])};
    const result=compareTarget(was,now,matches[0],next);
    if (a.kind!==b.kind || JSON.stringify(contract(base,a))!==JSON.stringify(contract(current,b))) {
      result.status='review'; result.reason='obligation-changed';
    }
    return {key,...result};
  });
}
