// The accessors of an interface have no code here, so only the object of another program can have a setter that adds to the list. The emitted code counts the rounds and stops the loop.
export interface Priced {
  get price(): number;
  set price(value: number);
}

export function reset(rows: readonly Priced[]): number {
  let sum: number = 0;
  for (const row of rows) {
    row.price = 1;
    sum += row.price;
  }
  return sum;
}
