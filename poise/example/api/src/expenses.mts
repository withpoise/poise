export function splitExpense(id: string, cents: number, people: string[], payer: string) {
  const remainder = cents % people.length;
  if (remainder > 1) throw new Error("Policy needed for multiple remaining cents");
  if (!people.includes(payer)) throw new Error("Payer must participate");
  return { id, shares: people.map(person => ({
    person, cents: Math.floor(cents / people.length) + (person === payer ? remainder : 0)
  })) };
}

export function balance(expense: ReturnType<typeof splitExpense>, person: string) {
  return { expense: expense.id, cents: expense.shares.find(s => s.person === person)?.cents };
}
