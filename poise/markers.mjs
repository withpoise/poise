// One trailing identifier per prose paragraph. Relationships stay in .poise.
// Scope is explicit: only documents registered in this repository participate.
import {indexDocument,sha} from './passages.mjs';

export function markerIndex({entities,read},indexes) {
  const declared = new Set([...entities.values()]
    .filter(row=>row.kind==='rules' && row.anchor.inline).map(row=>row.id));
  const found = new Map();
  if(!declared.size) return found;
  for(const doc of entities.values()) {
    if(doc.kind!=='documents') continue;
    const {passages}=indexes?.get(doc.path)??indexDocument(read(doc.path));
    for(const blocks of passages.values()) for(const block of blocks) {
      if(!block.text.includes('<!--p:')) continue;
      const match=/^([\s\S]+?)\s+<!--p:([a-z][a-z0-9_-]*)-->$/.exec(block.text);
      const where=doc.path+':'+block.line;
      if(!match || match[1].includes('<!--p:'))
        throw Error('Expected one ID at the end of a nonempty paragraph at '+where);
      const [,text,id]=match;
      if(!declared.has(id)) throw Error('Unknown rule ID '+id+' at '+where);
      if(found.has(id)) throw Error('Duplicate rule ID '+id+' at '+found.get(id).where+' and '+where);
      found.set(id,{where,doc,text,block,hash:sha(text),line:block.line,headings:block.section.headings});
    }
  }
  for(const id of declared) if(!found.has(id))
    throw Error('Missing rule ID '+id+' in registered documents. Restore <!--p:'+id+'--> on the intended paragraph.');
  return found;
}
