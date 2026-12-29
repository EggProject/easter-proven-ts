type Item = { value: number; following: Item | null };
function* walk(first: Item | null): Generator<number> {
  for (let item = first; item !== null; item = item.following) {
    yield item.value;
  }
}
function all(first: Item): number {
  let sum = 0;
  for (const value of walk(first)) {
    sum += value;
  }
  return sum;
}
console.log(all({ value: 1, following: { value: 2, following: null } }));

export {};
