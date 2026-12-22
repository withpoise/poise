// The same locator semantics are used for static inspection and revision comparisons.
import { createHash } from 'node:crypto';

export const sha = text => 'sha256:' + createHash('sha256').update(text).digest('hex');

function append(map, key, value) {
  if (!map.has(key)) map.set(key, []);
  map.get(key).push(value);
}

// A small Markdown subset: ATX headings, blank-line-delimited prose and fenced
// code. Retain the section even when it is empty so deletions are visible.
export function indexDocument(source) {
  const sections = new Map(), passages = new Map();
  const headings = [];
  function startSection() {
    const key = JSON.stringify(headings);
    const section = { key, headings: headings.map(h => h.title), blocks: [] };
    append(sections, key, section);
    return section;
  }
  let section = startSection(), fence = null, pending = [];
  function flush() {
    if (!pending.length) return;
    const text = pending.map(p => p.text).join('\n').trim();
    const block = { text, hash: sha(text), line: pending[0].line,
      slot: section.blocks.length, section };
    section.blocks.push(block);
    append(passages, block.hash, block);
    pending = [];
  }

  for (const [i, line] of source.replaceAll('\r\n', '\n').split('\n').entries()) {
    if (fence) {
      if (fence.test(line)) fence = null;
      continue;
    }
    const opening = /^ {0,3}(`{3,}|~{3,})/.exec(line);
    if (opening) {
      flush();
      fence = new RegExp('^ {0,3}' + opening[1][0] + '{' + opening[1].length + ',}\\s*$');
      continue;
    }
    const heading = /^ {0,3}(#{1,6})(?:[ \t]+(.*)|$)/.exec(line);
    if (heading) {
      flush();
      const depth = heading[1].length;
      while (headings.length && headings.at(-1).depth >= depth) headings.pop();
      headings.push({depth, title: (heading[2] ?? '').trim()});
      section = startSection();
    } else if (line.trim() === '') {
      flush();
    } else {
      pending.push({line: i + 1, text: line});
    }
  }
  flush();
  for (const bucket of sections.values()) {
    for (const s of bucket) {
      s.signature = sha(JSON.stringify(s.blocks.map(b => b.hash)));
      s.unique = bucket.length === 1;
    }
  }
  return { sections, passages };
}

// Optional [start,end) in Unicode code points within the normalized paragraph.
// Never apply old offsets to a changed paragraph.
export function selection(block, anchor) {
  if (!anchor.range) return {start: 0, end: [...block.text].length, text:block.text};
  const chars = [...block.text];
  const [start,end] = anchor.range;
  const text = chars.slice(start,end).join('');
  if (start >= end || end > chars.length || !text.trim()) throw Error('invalid selection range');
  return {start,end,text};
}
