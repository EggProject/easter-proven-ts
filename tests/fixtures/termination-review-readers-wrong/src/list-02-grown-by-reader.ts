type Item = { next: Item | null };
function* walk(first: Item | null): Generator<Item> {
  for (let item = first; item !== null; item = item.next) {
    yield item;
  }
}
function all(first: Item): number {
  let sum = 0;
  for (const item of walk(first)) {
    if (item.next === null) {
      item.next = { next: null };
    }
    sum += 1;
  }
  return sum;
}
all({ next: null });

export {};
