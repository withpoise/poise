import test from 'node:test';
import assert from 'node:assert/strict';
import {join} from 'node:path';
import {example,inspect} from './inspect.mjs';
import {verifyStele} from './stele-bridge.mjs';

// Feed the real verifier controlled executions. The separate browser trial
// covers the reporter with actual Playwright observations.
function fixture(){
  const graph=inspect([join(example,'chat')]);
  const journey=graph.journeys[0];
  graph.checks=graph.checks.filter(row=>row.rule==='chat/receipts');
  graph.edges=graph.edges.filter(([,rel,rule])=>rel!=='verifies'||rule==='chat/receipts');
  const outcomes=journey.outcomes.map(o=>({id:o.id,status:'passed',observed:o.occurrences}));
  const runs=[{key:graph.checks[0].key,passed:true},{key:journey.key,passed:true,outcomes}];
  return {graph,runs,snapshots:graph.snapshots};
}
test('a single journey supplies two rules without extra executions',()=>{
  const data=fixture();
  const before=structuredClone(data);
  assert.equal(verifyStele(data).verdict,'pass');
  assert.deepEqual(data,before);
  data.runs[0].passed=false;
  assert.equal(verifyStele(data).verdicts.execution,'failed');
});
test('a related step and successful journey alone cannot cover a third rule',()=>{
  const data=fixture();
  data.graph.checks=[];
  data.graph.edges=data.graph.edges.filter(([,rel])=>rel!=='verifies');
  data.runs.shift();
  assert.throws(()=>verifyStele(data),/No evidence linked to chat\/receipts/);
});
test('a later failed journey step preserves earlier observations without granting a journey pass',()=>{
  const data=fixture();
  const run=data.runs[1];
  run.passed=false;
  // A failure outside all mapped assertions leaves their evidence intact.
  assert.equal(verifyStele(data).verdict,'pass');
  assert.equal(run.passed,false);
  run.outcomes.at(-1).status='failed';
  assert.equal(verifyStele(data).verdicts.execution,'failed');
  assert.equal(run.outcomes[0].status,'passed');
});

test('one observation can support more than one explicit rule',()=>{
  const data=fixture();
  const [journey]=data.graph.journeys;
  const combined=journey.outcomes.find(o=>o.id==='jump_reaches_message');
  combined.rules=['chat/reading_position','chat/unread_boundary'];
  journey.outcomes=[combined];
  data.runs[1].outcomes=data.runs[1].outcomes.filter(o=>o.id===combined.id);
  assert.equal(verifyStele(data).verdict,'pass');
  data.runs[1].outcomes[0].status='failed';
  assert.equal(verifyStele(data).verdicts.execution,'failed');
});
test('absent, incomplete, duplicate, stale and unresolved evidence cannot pass',()=>{
  for(const change of [
    d=>d.runs.pop(),
    d=>d.runs[1].outcomes.pop(),
    d=>d.runs[1].outcomes[0].observed--,
    d=>d.runs[1].outcomes[0].status='incomplete',
    d=>d.runs[1].outcomes.push(d.runs[1].outcomes[0]),
    d=>d.snapshots={chat:'different'},
    d=>{const outcome=d.graph.journeys[0].outcomes[0]; delete outcome.line; outcome.review='ambiguous';}
  ]){
    const data=fixture();
    change(data);
    assert.notEqual(verifyStele(data).verdict,'pass',String(change));
  }
});

test('duplicate journey executions and direct runs masquerading as outcomes are rejected',()=>{
  const data=fixture();
  data.runs.push(data.runs[1]);
  assert.throws(()=>verifyStele(data),/Duplicate execution/);
  data.runs.pop();
  data.runs.push({key:'chat/read_history/divider_visible/chat/unread_boundary',passed:true});
  assert.throws(()=>verifyStele(data),/Unknown execution/);
});
