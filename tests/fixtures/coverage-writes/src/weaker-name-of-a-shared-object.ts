import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Plain = { price: number };
type Shelf = { readonly item: Item };

function lower(plain: Plain): void {
  plain.price = -1;
}

function lowerFirst(plains: Plain[]): void {
  const plain = plains[0];
  if (plain !== undefined) {
    plain.price = -1;
  }
}

function sameItems(items: Item[]): Item[] {
  return items;
}

export function copiedObject(shelf: Shelf): void {
  const copy: { item: Plain } = { ...shelf };
  copy.item.price = -1;
}

export function copiedArray(items: Item[]): void {
  lowerFirst(Array.from(items));
}

export function constantAssertion(shelf: Shelf): void {
  const shelves = [shelf] as const;
  const plain: Plain = shelves[0].item;
  plain.price = -1;
}

export function underAKey(items: { [name: string]: Item }): void {
  const plains: { [name: string]: Plain } = items;
  const plain = plains["tea"];
  if (plain !== undefined) {
    plain.price = -1;
  }
}

export function givenBack(items: Item[]): void {
  lowerFirst(sameItems(items));
}

export function fromAnIterator(items: Item[]): void {
  const step = items.values().next();
  if (step.done !== true) {
    lower(step.value);
  }
}

export function inACallback(items: Map<string, Item>): void {
  items.forEach((plain: Plain): void => {
    plain.price = -1;
  });
}

export function definedOnAnObject(item: Item): void {
  const target: { item: Plain } = { item: { price: 0 } };
  Object.defineProperty(target, "item", { value: item });
  target.item.price = -1;
}

export function inTheDefaultOfAParameter(
  item: Item,
  { plain = item }: { readonly plain?: Plain } = {},
): void {
  plain.price = -1;
}

export function throughAVariableWithoutAType(item: Item): void {
  const plains = { first: item };
  const change = (): void => {
    lower(plains.first);
  };
  change();
}

export class Shop {
  private readonly item: Item;

  public constructor(item: Item) {
    this.item = item;
  }

  public lowered(): void {
    lower(this.item);
  }

  public storedAndReadBack(other: { item: Item }): void {
    other.item = this.item;
    lower(other.item);
  }
}

export function loweredRight(items: Map<string, Item>): void {
  for (const item of items.values()) {
    item.price = 1;
  }
  for (const [, item] of items) {
    item.price = 2;
  }
}
