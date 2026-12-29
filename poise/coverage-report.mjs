// Read-only, normalized indexes. A hit belongs to an entire journey, never
// directly to a rule. The only bridge to a rule is a mapped observation.
import {inspect} from './inspect.mjs';
import {savedEvidence,outcomeEvidence} from './show.mjs';

export const coverageUsage='poise coverage [--rule ID | --file PATH] [--last | --run FILE] [--json]';

function options(args){
  const opts={};
  for(let i=0;i<args.length;i++){
    const flag=args[i];
    if(Object.hasOwn(opts,flag))throw Error(coverageUsage);
    if(flag==='--last')opts[flag]=true;
    else if(['--rule','--file','--run'].includes(flag)&&args[i+1]&&!args[i+1].startsWith('-'))opts[flag]=args[++i];
    else throw Error(coverageUsage);
  }
  if(opts['--last']&&opts['--run']||opts['--rule']&&opts['--file'])throw Error(coverageUsage);
  return opts;
}

export function coverageReport(args,{root=process.cwd(),graph=inspect([root]),saved}={}){
  const opts=options(args);
  const {locations}=graph;
  const evidence=saved??savedEvidence(root,opts['--run'],graph,opts['--last']);
  const inventory=graph.evidenceKeys?.coverage;
  const status=key=>{
    if(evidence.stale?.(key)??evidence.state==='stale')return 'stale';
    const result=evidence.results?.get(key);
    return result?(result.passed?'passed':'failed'):'not run';
  };
  const rows=new Map(graph.rules.map(r=>[r.key,{
    key:r.key,...locations[r.key],text:r.text,review:!!r.review,declared:[],checks:[],outcomes:[],relatedJourneys:[]
  }]));
  const declarations=new Map(),steps=new Map();
  for(const [a,rel,b] of graph.edges){
    if(rel==='implements'){
      const loc=locations[a];
      rows.get(b).declared.push({key:a,...loc});
      if(!declarations.has(loc.path))declarations.set(loc.path,new Set());
      declarations.get(loc.path).add(b);
    }
    if(rel==='relatesTo'){
      if(!steps.has(a))steps.set(a,[]);
      steps.get(a).push(b);
    }
  }
  for(const {key,rule,required} of graph.checks)
    rows.get(rule).checks.push({key,...locations[key],required,status:status(key)});
  const hits=new Map();
  const journeys=graph.journeys.map(({key,name,steps:ids,outcomes=[]})=>{
    const verdict=status(key);
    const result=evidence.results?.get(key);
    const measured=!!inventory?.targets[key] && verdict!=='stale' && !!result?.coverage;
    const files=measured?[...result.coverage.files].sort():null;
    const mapped=new Set();
    for(const outcome of outcomes)for(const rule of outcome.rules){
      const o=outcomeEvidence(evidence,key,outcome,rule);
      rows.get(rule).outcomes.push({...o,journey:key,step:outcome.step,line:outcome.line,
        status:o.status??(o.stale?'stale':'not run')});
      mapped.add(rule);
    }
    for(const rule of new Set(ids.flatMap(id=>steps.get(id)??[])))
      if(!mapped.has(rule))rows.get(rule).relatedJourneys.push(key);
    for(const path of files??[]){
      if(!hits.has(path))hits.set(path,[]);
      hits.get(path).push(key);
    }
    return {key,name,test:locations[key],status:verdict,files,mappedRules:[...mapped].sort()};
  });
  const rules=[...rows.values()];
  for(const r of rules){
    const passes=item=>item.status==='passed';
    r.passingCheck=r.checks.some(passes);
    r.passingOutcome=r.outcomes.some(passes);
    r.hasPassingEvidence=r.passingCheck||r.passingOutcome;
    r.gaps=[...new Set([...r.checks,...r.outcomes].filter(x=>!passes(x)).map(x=>x.status))].sort();
    if(r.review&&!r.gaps.includes('review'))r.gaps.push('review');
    if(!r.checks.length&&!r.outcomes.length)r.gaps.push('unlinked');
  }
  const watched=Object.keys(inventory?.files??{}).sort();
  const measured=journeys.filter(j=>j.files);
  const targets=Object.keys(inventory?.targets??{});
  const summary={
    rules:rules.length,passingCheck:rules.filter(r=>r.passingCheck).length,
    passingOutcome:rules.filter(r=>r.passingOutcome).length,
    anyPassing:rules.filter(r=>r.hasPassingEvidence).length,
    withGaps:rules.filter(r=>r.gaps.length).length,
    runtime:inventory?{roots:[...new Set(Object.values(inventory.targets).flat())].sort(),
      targeted:targets.length,reported:measured.length,watched:watched.length,
      observed:measured.length?hits.size:null,
      shared:[...hits.values()].filter(keys=>keys.length>1).length,
      fallback:evidence.changes?.fallback??null}:null
  };
  const selected=opts['--rule'];
  const focus=selected&&rules.find(r=>r.key===selected||r.key.endsWith('/'+selected));
  if(selected&&!focus)throw Error('Unknown rule '+selected);
  const file=opts['--file']?.replace(/^\.\//,'');
  if(opts['--file']&&(!file||file.startsWith('/')||file.includes('\\')||file.split('/').some(s=>!s||s==='..'||s==='.')))
    throw Error('Use a project-relative file path.');
  const observedBy=path=>hits.get(path)??[];
  const byKey=new Map(journeys.map(j=>[j.key,j]));
  function describe(path){
    let state='outside scope';
    if(inventory&&Object.hasOwn(inventory.files,path)){
      if(hits.has(path))state='observed';
      else state=targets.every(k=>byKey.get(k).files||!inventory.targets[k].some(d=>path.startsWith(d+'/')))
        ?'not observed':'unknown';
    }
    return {path,state,declaredRules:[...(declarations.get(path)??[])].sort(),observedBy:observedBy(path)};
  }
  const visibleJourneys=file?journeys.filter(j=>observedBy(file).includes(j.key)):
    focus?journeys.filter(j=>j.mappedRules.includes(focus.key)||focus.relatedJourneys.includes(j.key)):journeys;
  const keys=new Set(file?[...(declarations.get(file)??[]),...visibleJourneys.flatMap(j=>j.mappedRules)]:[]);
  const paths=file?[file]:focus?[...focus.declared.map(d=>d.path),
    ...visibleJourneys.flatMap(j=>j.mappedRules.includes(focus.key)?j.files??[]:[])]:[...watched,...declarations.keys()];
  return {schema:1,scope:'project',summary,evidence:evidence.match??evidence.state,overall:evidence.overall??null,
    focus:focus?{rule:focus.key}:file?{file}:null,
    rules:file?rules.filter(r=>keys.has(r.key)):focus?[focus]:rules,
    journeys:visibleJourneys,files:[...new Set(paths)].sort().map(describe)};
}

export function renderCoverage({summary:s,evidence,overall,focus,rules,journeys,files}){
  const shared=new Set(files.filter(f=>f.observedBy.length>1).map(f=>f.path));
  const out=['Project · '+s.anyPassing+'/'+s.rules+' rules with some passing evidence · '+s.passingCheck+
    ' with passing checks · '+s.passingOutcome+' with passing journey outcomes · '+s.withGaps+' with gaps or review',
    'Evidence · '+evidence+(overall===null?' · no current project verdict':overall?' · project passed':' · project blocked')];
  if(evidence==='not supplied')out.push('Add --last or --run FILE to include results.');
  const rt=s.runtime;
  out.push(rt?'Runtime · '+(rt.observed??'unknown')+'/'+rt.watched+' watched files observed · '+
    rt.reported+'/'+rt.targeted+' journeys reported · '+rt.shared+' shared files':'Runtime · no monitored files');
  if(rt?.fallback)out.push('Rerun needed · '+rt.fallback);
  if(focus?.file){
    const f=files[0];
    out.push('',f.path+' · '+f.state,'Declared rules · '+(f.declaredRules.join(', ')||'none'));
    for(const j of journeys)out.push('Observed in '+j.key+' · '+j.status+' · mapped rules · '+(j.mappedRules.join(', ')||'none'));
  }
  for(const r of rules){
    const count=items=>items.filter(x=>x.status==='passed').length+'/'+items.length;
    out.push('',r.key+' · '+r.path+':'+r.line+' · checks '+count(r.checks)+' · outcomes '+count(r.outcomes)+
      (r.gaps.length?' · '+r.gaps.join(', '):''));
    if(focus){
      out.push('  '+r.text);
      for(const d of r.declared)out.push('  Declared · '+d.path+(d.line?':'+d.line:'')+' · '+d.name);
      for(const c of r.checks)out.push('  Check · '+c.status+' · '+c.key+' · '+c.path+(c.line?':'+c.line:''));
      for(const o of r.outcomes)out.push('  '+o.journey+' · '+o.status+' · '+o.name);
      for(const key of r.relatedJourneys)out.push('  Related only · '+key+' · no mapped outcome');
    }
  }
  if(focus?.rule)for(const j of journeys){
    if(!j.mappedRules.includes(focus.rule))continue;
    out.push('',j.key+' · '+j.status+' · '+(j.files?j.files.length+' observed files':'no current file observations'));
    for(const path of j.files??[])out.push('  '+path+(shared.has(path)?' (shared)':''));
  }
  if(rt)out.push('','Files were observed across whole journeys. Shared setup can run alongside any assertion.');
  return out.join('\n').replace(/[\x00-\x08\x0b-\x1f\x7f-\x9f]/g,'');
}
