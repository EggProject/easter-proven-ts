export function failing(amount: number): number {
  if (amount > 100) {
    throw "too large";
  }
  return amount;
}
