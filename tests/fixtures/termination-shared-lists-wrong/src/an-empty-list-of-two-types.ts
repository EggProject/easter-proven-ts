// An empty list has every type of a list, so the types do not tell the two apart.
export function run(): void {
  const empty: never[] = [];
  const pairs: [number, number][] = empty;
  const numbers: number[] = empty;
  const box = { numbers, pairs };
  box.numbers.push(1);
  for (const pair of box.pairs) {
    box.numbers.push(2);
    box.numbers.push(pair.length);
  }
}
