export function splitHotelBill(cents: number, guests: string[], payer: string, organiser: string) {
  if (!Number.isSafeInteger(cents) || cents < 0) throw new Error('Expected whole, non-negative cents');
  if (new Set(guests).size !== guests.length || !guests.includes(payer) || !guests.includes(organiser))
    throw new Error('Use distinct guests, including the payer and organiser');
  const extra = cents % guests.length;
  if (extra > 1) throw new Error('TBD: who covers multiple cents?');
  const share = Math.floor(cents / guests.length);
  return Object.fromEntries(guests.map(guest => [guest, share + (guest === organiser ? extra : 0)]));
}
