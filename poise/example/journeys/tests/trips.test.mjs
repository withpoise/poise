import {test} from 'node:test';
import assert from 'node:assert/strict';
import {splitBill, openBill} from '../src/trips.mjs';

test('organiser covers the cent', () => {
  const bill = splitBill(1000, ['Maya','Leo','Ari'], 'Leo');
  assert.deepEqual([...bill.values()], [333,334,333]);
});

test('readers see their share', () => {
  const bill = new Map([['Maya',333],['Leo',334]]);
  assert.equal(openBill(bill,'Maya'),333);
  assert.throws(() => openBill(bill,'Tom'), /Not a guest/);
});

test('Leo opens the bill Maya shared', () => {
  const shared = splitBill(1000, ['Maya','Leo','Ari'], 'Leo');
  assert.equal(openBill(shared,'Leo'),334);
});

test('Maya checks a previous bill', () => {
  const previous = splitBill(999, ['Maya','Leo','Ari'], 'Leo');
  assert.equal(openBill(previous,'Maya'),333);
});
