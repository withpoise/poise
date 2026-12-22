import test from 'node:test';
import assert from 'node:assert/strict';
import {splitHotelBill} from '../src/hotel.mts';

test('Leo covers the extra cent when Maya pays for three guests', () => {
  const split = (cents: number) => splitHotelBill(cents, ['Ari', 'Maya', 'Leo'], 'Maya', 'Leo');
  const shares = split(1000);
  assert.equal(Object.values(shares).reduce((a,b) => a+b, 0), 1000);
  const euros = (amount: number) => '€'+(amount/100).toFixed(2);
  assert.ok(shares.Leo === 334 && shares.Maya === 333,
    'Expected Leo to cover the extra cent. Maya owes '+euros(shares.Maya)+' and Leo owes '+euros(shares.Leo)+'.');
  assert.deepEqual(shares, {Ari:333, Maya:333, Leo:334});
  assert.deepEqual(splitHotelBill(1000, ['Leo', 'Ari', 'Maya'], 'Leo', 'Ari'),
    {Leo:333, Ari:334, Maya:333});
  assert.deepEqual(split(999), {Ari:333, Maya:333, Leo:333});
  assert.throws(() => split(1001), /TBD/);
});
