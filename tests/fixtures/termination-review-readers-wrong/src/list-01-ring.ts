type Item = { next: Item | null };
function* walk(first: Item | null): Generator<Item> {
  for (let item = first; item !== null; item = item.next) {
    yield item;
  }
}
function all(first: Item): number {
  return [...walk(first)].length;
}
const ring: Item = { next: null };
ring.next = ring;
all(ring);

export {};
