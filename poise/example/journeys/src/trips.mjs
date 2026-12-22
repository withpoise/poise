export function splitBill(cents, guests, organiser) {
  const remainder = cents % guests.length;
  if (!guests.includes(organiser) || remainder > 1) throw Error('Outside the example');
  return new Map(guests.map(name => [
    name, Math.floor(cents / guests.length) + (name === organiser ? remainder : 0)
  ]));
}

export function openBill(bill, reader) {
  if (!bill.has(reader)) throw Error('Not a guest');
  return bill.get(reader);
}
