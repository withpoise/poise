import assert from 'node:assert/strict';
import { pathToFileURL } from 'node:url';

const [module, scenario] = process.argv.slice(2);
const status = { textContent: '', scrollIntoView() {} };
globalThis.requestAnimationFrame = (callback) => callback();
const snapshot = { phase: 'implementation', digest: 'shown', scope: { kind: 'change', id: 'example' } };
const requests = [];
let respond = () => new Response(JSON.stringify(snapshot));
globalThis.document = { getElementById: () => status };
globalThis.location = { href: 'http://127.0.0.1/secret/?phase=implementation' };
globalThis.fetch = async (url, options) => { requests.push({ url, options }); return respond(url, options); };
await import(pathToFileURL(module).href);
const decision = { kind: 'confirmedDecision', phase: 'implementation', digest: 'shown',
  action: { scope: snapshot.scope }, reviewer: 'Reviewer', decision: 'approved' };

if (scenario === 'errors') {
  for (const [body, code, expected] of [
    ['Forbidden\n', 403, 'Forbidden'],
    [JSON.stringify({ error: 'Disk write failed' }), 400, 'Disk write failed'],
    [JSON.stringify({ error: { code: 'read_only', message: 'Session is read-only' } }), 403, 'Session is read-only'],
    ['', 503, 'Review request failed.'],
    ['{}', 500, 'Review request failed.'],
    ['{"error":{}}', 500, 'Review request failed.'],
    ['{"error":', 500, 'Review request failed.'],
    ['<html>Unavailable</html>', 502, 'Review request failed.'],
    ['{"error":"   "}', 400, 'Review request failed.'],
    ['{"error":{"message":""}}', 400, 'Review request failed.'],
    ['null', 500, 'Review request failed.'],
  ]) {
    respond = () => new Response(body, { status: code });
    await globalThis.bridge.send(decision);
    assert.equal(status.textContent, `HTTP ${code}: ${expected}`);
    assert.ok(requests.at(-1).url.pathname.endsWith('/api/record'));
  }
  respond = () => new Response('not JSON');
  await globalThis.bridge.send(decision);
  assert.match(status.textContent, /HTTP 200: Invalid review response/);
  respond = () => { throw new Error('Network disconnected'); };
  await globalThis.bridge.send(decision);
  assert.equal(status.textContent, 'Network disconnected');
  respond = () => new Response(JSON.stringify({ error: 'Phase unavailable' }), { status: 400 });
  await globalThis.bridge.send({ ...decision, kind: 'requestPhase', phase: 'plan' });
  assert.deepEqual(globalThis.bridge.phaseRequest, { pending: false, error: 'HTTP 400: Phase unavailable' });
  assert.equal(status.textContent, 'HTTP 400: Phase unavailable');
} else {
  const before = requests.length;
  await globalThis.bridge.send({ ...decision, digest: 'stale' });
  assert.equal(requests.length, before);
  assert.match(status.textContent, /Review changed.*Refresh/);
  let finish;
  respond = () => new Promise((resolve) => { finish = resolve; });
  const pending = globalThis.bridge.send(decision);
  await globalThis.bridge.send(decision);
  assert.equal(requests.length, before + 1, 'pending action must suppress duplicate POSTs');
  finish(new Response(JSON.stringify(snapshot)));
  await pending;
  assert.equal(status.textContent, 'Review updated from Stele.');
  respond = (url) => url.pathname.endsWith('/api/record')
    ? new Response(JSON.stringify({ error: 'Digest conflict' }), { status: 409 })
    : new Response('Host unavailable', { status: 503 });
  await assert.doesNotReject(globalThis.bridge.send(decision));
  assert.equal(status.textContent, 'HTTP 409: Digest conflict Refresh failed: HTTP 503: Host unavailable');
  respond = (url) => url.pathname.endsWith('/api/record')
    ? new Response(JSON.stringify({ error: 'Digest conflict' }), { status: 409 })
    : new Response(JSON.stringify({ ...snapshot, digest: 'refreshed' }));
  await globalThis.bridge.send(decision);
  assert.equal(globalThis.bridge.snapshot.digest, 'refreshed');
  assert.equal(status.textContent, 'HTTP 409: Digest conflict');
  const count = requests.length;
  respond = () => new Response(JSON.stringify({ error: 'A changed file is forbidden' }), { status: 403 });
  await globalThis.bridge.send({ ...decision, digest: 'refreshed' });
  assert.equal(requests.length, count + 1, 'only conflicts trigger an automatic refresh');
}
