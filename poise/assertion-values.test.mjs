import {test} from 'node:test';
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {failureValues,playwrightValues,junitValues,xctValues} from './assertion-values.mjs';
import {nativeProbe} from './native-probes.mjs';
import OutcomeReporter from './playwright-reporter.mjs';

function useDefault(t){
  const old=process.env.POISE_FAILURE_VALUES;
  t.after(()=>{if(old===undefined)delete process.env.POISE_FAILURE_VALUES;else process.env.POISE_FAILURE_VALUES=old});
  delete process.env.POISE_FAILURE_VALUES;
}

test('numeric failure comparisons default on and never collect a string or raw log',t=>{
  useDefault(t);
  const message='private selector\nExpected: \x1b[32m< 2\x1b[0m\nReceived: 24\n';
  const test={location:{file:'test.ts'}};
  const run=()=>{
    const reporter=new OutcomeReporter(),result={};
    reporter.onStepEnd(test,result,{category:'expect',location:{file:'test.ts',line:9,column:2},error:{message}});
    return reporter.events.get(result);
  };
  const events=run();
  assert.deepEqual(failureValues(events),{comparison:{expected:2,actual:24,operator:'lt',line:9}});
  assert.doesNotMatch(JSON.stringify(events),/private/);
  assert.deepEqual(failureValues([...events,...events]),{});
  assert.deepEqual(failureValues([{...events[0],status:'passed'}]),{});
  process.env.POISE_FAILURE_VALUES='1';
  assert.deepEqual(run(),events);
  for(const setting of ['0','invalid']){
    process.env.POISE_FAILURE_VALUES=setting;
    assert.equal(run()[0].comparison,undefined);
    assert.deepEqual(failureValues(events),{});
  }
  for(const body of ['Expected: "10"\nReceived: "12"',message+message,'Expected: 1e500\nReceived: 3'])
    assert.equal(playwrightValues(body),undefined);
  assert.equal(junitValues('INSTRUMENTATION_STATUS: stack=java.lang.AssertionError: expected:<x> but was:<y>'),undefined);
  assert.equal(xctValues('XCTAssertEqual failed: ("x") is not equal to ("y")'),undefined);
});

function make(path,code){
  return nativeProbe({path},code,[{line:1,endLine:1,
    fingerprint:'sha256:'+createHash('sha256').update(code).digest('hex')}]);
}
const key=probe=>probe.source.match(/POISE_[a-f0-9]+_0_/)[0];
test('XCTest stops on the attributed line, or reports a failure once when it continues',t=>{
  useDefault(t);
  for(const continues of [true,false]){
    const p=make('UITests/Demo.swift','XCTAssertEqual(amount, 0, accuracy: 2)');
    const matcher=continues?'XCTAssertEqual':'XCTAssertEqualWithAccuracy';
    const line='Demo.swift:5: error: -[Tests testAmount] : '+matcher+' failed: ("-11.5") is not equal to ("0.0") +/- ("2.0") - ';
    p.collect(key(p)+'begin_4\n'+line+(continues?'\n'+key(p)+'failed':''));
    assert.equal(p.observations().length,1);
    assert.deepEqual(p.observations()[0].comparison,{expected:0,actual:-11.5,operator:'within',tolerance:2,line:1});
  }
  const p=make('Demo.swift','XCTAssertTrue(ready)');
  p.collect(key(p)+'begin_4\nDemo.swift:7: error: test : XCTAssertTrue failed: false');
  assert.deepEqual(p.observations(),[]);
});

test('Android associates numeric JUnit output with the failing probe only',t=>{
  useDefault(t);
  const p=make('Demo.kt','assertEquals(0, actual)');
  const stack='INSTRUMENTATION_STATUS: stack=java.lang.AssertionError: expected:<0> but was:<12.5>';
  p.collect(stack);
  assert.deepEqual(p.observations(),[]);
  p.collect('INSTRUMENTATION_STATUS: poise='+key(p)+'failed\nINSTRUMENTATION_STATUS_CODE: 2\n'+stack);
  assert.deepEqual(p.observations()[0].comparison,{expected:0,actual:12.5,line:1});
});

test('disabling native comparisons keeps both failures and drops their values',t=>{
  useDefault(t);
  process.env.POISE_FAILURE_VALUES='0';
  const ios=make('Demo.swift','XCTAssertEqual(value, 0)');
  ios.collect(key(ios)+'begin_4\nDemo.swift:5: error: test : XCTAssertEqual failed: ("12") is not equal to ("0")');
  const android=make('Demo.kt','assertEquals(0, actual)');
  android.collect('INSTRUMENTATION_STATUS: poise='+key(android)+'failed\nINSTRUMENTATION_STATUS_CODE: 2\nINSTRUMENTATION_STATUS: stack=java.lang.AssertionError: expected:<0> but was:<12>');
  for(const probe of [ios,android]){
    const rows=probe.observations();
    assert.equal(rows.length,1);
    assert.equal(rows[0].status,'failed');
    assert.equal(rows[0].comparison,undefined);
  }
});
