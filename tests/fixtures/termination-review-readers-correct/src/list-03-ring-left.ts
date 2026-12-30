type Item = { value: number; next: Item };
function* walk(first: Item): Generator<number> {
  for (let item: Item | null = first; item !== null; item = item.next) {
    yield item.value;
  }
}
function two(first: Item): number {
  let sum = 0;
  for (const value of walk(first)) {
    sum += value;
    break;
  }
  return sum;
}
const ring = { value: 1 } as Item;
ring.next = ring;
console.log(two(ring));

export {};
