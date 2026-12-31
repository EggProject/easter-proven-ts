import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Item = { price: PositiveOrZeroNumber };
type Ticket = { price: PositiveOrZeroNumber; day: string };
type Weak = { price: number };

export function ofTuples(pairs: [Item, Item][]): readonly number[] {
  return pairs.map((pair: [Weak, Weak]): number => {
    pair[0].price = -1;
    return 1;
  });
}

export function ofTuplesInAPattern(pairs: [Item, Item][]): void {
  pairs.forEach(([first]: [Weak, Weak]): void => {
    first.price = -1;
  });
}

export function ofTuplesOfNumbers(pairs: [PositiveOrZeroNumber, string][]): readonly number[] {
  return pairs.map((pair: [number, string]): number => {
    pair[0] = -1;
    return 1;
  });
}

export function ofAUnion(items: (Item | Ticket)[]): readonly number[] {
  return items.map((item: Weak): number => {
    item.price = -1;
    return 1;
  });
}

export function ofMaps(shelves: Map<string, Item>[]): readonly number[] {
  return shelves.map((shelf: Map<string, Weak>): number => {
    shelf.set("first", { price: -1 });
    return 1;
  });
}

export function ofSets(shelves: Set<Item>[]): readonly number[] {
  return shelves.map((shelf: Set<Weak>): number => {
    shelf.add({ price: -1 });
    return 1;
  });
}

export function onlyRead(pairs: [Item, Item][], items: (Item | Ticket)[], shelves: Map<string, Item>[]): number {
  pairs.map((pair: [Weak, Weak]): number => pair.length);
  items.map((item: { readonly price: number }): number => item.price);
  shelves.map((shelf: ReadonlyMap<string, Weak>): number => shelf.size);
  return 1;
}

export function ofMapsInAForEach(shelves: Map<string, Item>[]): void {
  shelves.forEach((shelf: Map<string, Weak>): void => {
    shelf.set("first", { price: -1 });
  });
}

export function onlyReadInALoop(items: Item[], pairs: [Item, Item][], log: { count: number }): void {
  items.forEach(({ price }: Weak): void => {
    log.count = price;
  });
  log.count = pairs.reduce((sum: number, pair: [Weak, Weak]): number => (sum < 5 ? sum : pair.length), 0);
}
