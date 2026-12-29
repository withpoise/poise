// Read-only continuity check. It must see the accepted base, even when the
// candidate contains a new fingerprint or has removed a rule altogether.
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { readDeclarations } from './inspect.mjs';
import { directory, gitTree } from './sources.mjs';
import { indexDocument, selection } from './passages.mjs';
import { compareBindings } from './targets.mjs';
import { markerIndex } from './markers.mjs';

function location(path, block) {
  return {path, line:block.line, headings:block.section.headings, paragraph:block.text};
}

// A near-copy may be the edited original. Similarity can only escalate an
// otherwise stable result. It never picks a target. Index fresh text once
// per pair of immutable documents, not once per rule.
const changes = new WeakMap();
function phrases(text) {
  const words=text.toLowerCase().match(/[\p{L}\p{N}]+/gu) ?? [];
  const result=new Set();
  for(let i=2;i<words.length;i++) result.add(words.slice(i-2,i+1).join(' '));
  return result;
}
function competingPassages(base, candidate, old) {
  if (!changes.has(base)) changes.set(base,new WeakMap());
  const byCandidate=changes.get(base);
  if (!byCandidate.has(candidate)) {
    const index=new Map();
    for (const [hash,hits] of candidate.passages) {
      if (hits.length <= (base.passages.get(hash)?.length ?? 0)) continue;
      for (const phrase of phrases(hits[0].text)) {
        if (!index.has(phrase)) index.set(phrase,[]);
        index.get(phrase).push(...hits);
      }
    }
    byCandidate.set(candidate,index);
  }
  const added=byCandidate.get(candidate), scores=new Map();
  const keys=phrases(old.text);
  for (const phrase of keys) {
    for (const block of added.get(phrase) ?? []) {
      scores.set(block,(scores.get(block) ?? 0)+1);
    }
  }
  return [...scores].filter(([,n])=>n>=2 && n*2>=keys.size).map(([block])=>block);
}

// An exact match does not establish intent. Permit the same text in the same
// unique section, with the same surrounding prose in the same order. No fuzzy
// match or changed locator can inherit an accepted binding.
export function comparePassage(base, candidate, anchor, proposed = anchor, context = 'section') {
  const prior = base.index.passages.get(anchor.paragraph) ?? [];
  if (prior.length !== 1) throw Error('unresolved base passage in '+base.path);
  const old = prior[0], selected = selection(old,anchor);
  const before = {...location(base.path,old), selected:selected.text};
  const found = candidate.index.passages.get(anchor.paragraph) ?? [];
  const matches = found.map(b=>location(candidate.path,b));
  const slots = (candidate.index.sections.get(old.section.key) ?? [])
    .map(s=>s.blocks[old.slot]).filter(Boolean)
    .filter(b=>b.hash!==old.hash).map(b=>location(candidate.path,b));
  const review = reason => ({status:'review',reason,before,matches,slots});
  if (proposed.paragraph!==anchor.paragraph ||
      JSON.stringify(proposed.range)!==JSON.stringify(anchor.range)) {
    const targets = candidate.index.passages.get(proposed.paragraph) ?? [];
    return {...review('anchor-changed'), proposed:targets.map(b=>({
      ...location(candidate.path,b),selected:selection(b,proposed).text
    }))};
  }
  if (!found.length) return review('changed-or-missing');
  if (found.length>1) return review('multiple-matches');
  if (base.path!==candidate.path || base.id!==candidate.id) return review('document-changed');
  const current = found[0];
  if (old.section.key!==current.section.key) return review('different-section');
  if (!old.section.unique || !current.section.unique) return review('repeated-heading');
  if (old.section.signature!==current.section.signature) {
    // Alternative for measurement only. Preserve both neighbours, including
    // the boundaries of a section. Repeated local context is not unique proof.
    const sameNeighbours=[-1,1].every(offset=>
      old.section.blocks[old.slot+offset]?.hash===current.section.blocks[current.slot+offset]?.hash);
    if (context!=='neighbours' || !sameNeighbours) return review('section-edited');
  }
  const competitors=competingPassages(base.index,candidate.index,old);
  if (competitors.length) return {...review('competing-wording'),
    alternatives:competitors.map(b=>location(candidate.path,b))};
  return {status:'stable',before,after:matches[0]};
}

function documentStore(repo) {
  const {config,entities,read}=repo, markers=markerIndex(repo);
  const cache = new Map(), claims = new Set(), rules = new Map();
  for (const [id,row] of entities) {
    if (row.kind!=='rules') continue;
    if(row.anchor.inline) {
      const hit=markers.get(id);
      rules.set(id,{marker:{path:hit.doc.path,line:hit.line,headings:hit.headings,paragraph:hit.text},
        anchor:row.anchor,block:hit.block,document:hit.doc.id});
      continue;
    }
    const doc = entities.get(row.document);
    if (doc?.kind!=='documents') throw Error('missing document for '+id);
    if (!cache.has(doc.path)) cache.set(doc.path,indexDocument(read(doc.path)));
    const index = cache.get(doc.path);
    const hits = index.passages.get(row.anchor.paragraph) ?? [];
    if (hits.length===1) {
      const {start,end}=selection(hits[0],row.anchor);
      const claim=JSON.stringify([doc.path,row.anchor.paragraph,start,end]);
      if (claims.has(claim)) throw Error('duplicate passage for '+id);
      claims.add(claim);
    }
    rules.set(id,{doc:{path:doc.path,id:row.document,index},anchor:row.anchor});
  }
  function sectionAt(old) {
    const doc=entities.get(old.document);
    if(doc?.kind!=='documents')return [];
    if(!cache.has(doc.path))cache.set(doc.path,indexDocument(read(doc.path)));
    const sections=cache.get(doc.path).sections.get(old.block.section.key)??[];
    return sections.flatMap(section=>section.blocks.map(block=>({path:doc.path,block})));
  }
  return {id:config.repo,rules,sectionAt};
}

// A clean Git merge can leave the only surviving ID on a stale copy while
// another author rewrites the original without its ID. Never attach by
// similarity. Flag new unmarked text at the former position for review.
function possibleReplacement(old,current,candidate){
  if(old.document===current.document && old.block.section.key===current.block.section.key &&
    old.block.slot===current.block.slot && old.block.line===current.block.line)return [];
  const known=new Set(old.block.section.blocks.map(block=>block.hash));
  return candidate.sectionAt(old)
    .filter(({block})=>block.slot===old.block.slot && !known.has(block.hash) && !block.text.includes('<!--p:'))
    .map(({path,block})=>location(path,block));
}

export function reconcile(baseSource, candidateSource) {
  const prior=readDeclarations(baseSource), next=readDeclarations(candidateSource);
  const base=documentStore(prior), candidate=documentStore(next);
  if (base.id!==candidate.id) throw Error('repository identity mismatch');
  const rows=[];
  const ids = new Set([...base.rules.keys(),...candidate.rules.keys()]);
  for (const id of [...ids].sort()) {
    const old=base.rules.get(id), current=candidate.rules.get(id);
    const key=base.id+'/'+id;
    if(old?.marker || current?.marker) {
      const before=old?.marker, after=current?.marker;
      const slots=before && after?possibleReplacement(old,current,candidate):[];
      const reason=!old?'rule-added':!current?'rule-removed':
        !before||!after?'anchor-changed':
        before.paragraph!==after.paragraph?'wording-changed':
        slots.length?'possible-unmarked-rewrite':
        old.anchor.paragraph!==current.anchor.paragraph?'baseline-changed':null;
      rows.push({key,status:reason?'review':'stable',before,after,
        ...(reason?{reason,slots,proposed:after?[after]:[]}:{})});
      continue;
    }
    if (!old || !current) {
      const {doc,anchor}=old ?? current;
      const blocks=doc.index.passages.get(anchor.paragraph) ?? [];
      if (old && blocks.length!==1) throw Error('unresolved base passage for '+key);
      rows.push({key,status:'review',reason:old?'rule-removed':'rule-added',
        matches:blocks.map(b=>location(doc.path,b))});
      continue;
    }
    rows.push({key,...comparePassage(old.doc,current.doc,old.anchor,current.anchor)});
  }
  rows.push(...compareBindings(baseSource,candidateSource,prior,next));
  return {base:baseSource.commit ?? 'directory',review:rows.filter(r=>r.status==='review').length,rows};
}

export function print(report) {
  const target=(label,b)=>console.log('  '+label+' '+b.path+(b.line?':'+b.line:'')+' · '+[...b.suite??[],b.name].join(' › '));
  const show = (label,b) => console.log('  '+label+' '+b.path+':'+b.line+' · '+
    b.headings.join(' / ')+'\n    '+(b.selected ?? b.paragraph));
  for (const row of report.rows) {
    console.log([row.status.toUpperCase(),row.key,row.reason].filter(Boolean).join(" "));
    if (row.status==='stable') continue;
    if(row.kind) {
      if(row.before) target('Base',row.before);
      for (const t of row.matches??[]) target('Current',t);
      for (const t of row.proposed??[]) target('Proposed',t);
      for (const t of row.suggestions??[]) target('Possible match',t);
      continue;
    }
    if (row.before) show('Base',row.before);
    for(const block of row.slots ?? []) show('Previous position now',block);
    for(const block of row.matches ?? []) show('Exact text',block);
    for(const block of row.alternatives ?? []) show('Possible rewrite',block);
    for(const block of row.proposed ?? []) show('Proposed',block);
  }
  console.log(report.review+' of '+report.rows.length+' links need review.');
}

if (process.argv[1] && resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  try {
    const [root,flag,base,format,...rest]=process.argv.slice(2);
    if (!base || !['--base','--base-dir'].includes(flag) ||
        (format!==undefined && format!=='--json') || rest.length)
      throw Error('Usage: node reconcile.mjs ROOT (--base GIT_REF | --base-dir DIRECTORY) [--json]');
    const report=reconcile(flag==='--base'?gitTree(root,base):directory(base),directory(root));
    if (format==='--json') console.log(JSON.stringify(report,null,2));
    else print(report);
    if (report.review) process.exitCode=1;
  } catch (e) {
    console.error(e.message);
    process.exitCode=2;
  }
}
