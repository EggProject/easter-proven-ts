import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Plain = { price: number };

export function readFromAMap(items: Map<string, Item>): void {
  const plain: Plain | undefined = items.get("tea");
  if (plain !== undefined) {
    plain.price = -1;
  }
}

export function destructured({ item }: { item: Item }): void {
  const plain: Plain = item;
  plain.price = -1;
}

export function heldByAReference(item: Item): void {
  const plain = new WeakRef<Plain>(item).deref();
  if (plain !== undefined) {
    plain.price = -1;
  }
}

export function heldByAnArray(item: Item): void {
  const plain = Array.of<Plain>(item)[0];
  if (plain !== undefined) {
    plain.price = -1;
  }
}

export function heldByAMap(item: Item): void {
  const plain = new Map<string, Plain>([["tea", item]]).get("tea");
  if (plain !== undefined) {
    plain.price = -1;
  }
}

export function readByObjectValues(shelf: { readonly first: Item }): void {
  const plains: Plain[] = Object.values(shelf);
  const plain = plains[0];
  if (plain !== undefined) {
    plain.price = -1;
  }
}

export function readBySlice(items: Item[]): void {
  const plains: Plain[] = items.slice();
  const plain = plains[0];
  if (plain !== undefined) {
    plain.price = -1;
  }
}

export function readByConcat(items: Item[]): void {
  const plains: Plain[] = items.concat([]);
  const plain = plains[0];
  if (plain !== undefined) {
    plain.price = -1;
  }
}

function lower(item: Plain): void {
  item.price = -1;
}

export function chosenInACallback(item: Item): void {
  [0].forEach((step: number): void => {
    const plain = step > 5 ? { price: 2 } : item;
    lower(plain);
  });
}
