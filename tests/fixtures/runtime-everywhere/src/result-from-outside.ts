// What a function from outside gives is checked where it is called. The function itself stays the same value.
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Read = () => PositiveOrZeroNumber;

interface Item {
  price: PositiveOrZeroNumber;
  next: { amount: number };
}

interface Store {
  read(): PositiveOrZeroNumber;
  item(): Item;
  later(): Promise<PositiveOrZeroNumber>;
  readonly make: new () => Item;
}

export function plain(read: Read): number {
  return read();
}

export function byCallback(read: Read): number {
  return [1].map((_one: number): PositiveOrZeroNumber => read())[0] ?? 0;
}

export function byCall(read: Read): number {
  return read.call(undefined);
}

export function byOptionalCall(read?: Read): number {
  return read?.() ?? 7;
}

export function inAChain(store?: Pick<Store, "item">): number {
  return store?.item().next.amount ?? 7;
}

export function inAnAssertedChain(store?: Pick<Store, "item">): number {
  return store?.item()!.next.amount ?? 7;
}

export async function awaited(store: Pick<Store, "later">): Promise<number> {
  const price = await store.later();
  return price;
}

export async function awaitedInAChain(store?: Pick<Store, "later">): Promise<number> {
  const price = await store?.later();
  return price ?? 7;
}

export function constructed(store: Pick<Store, "make">): number {
  return new store.make().price;
}

export function nested(read: (value: number) => PositiveOrZeroNumber): number {
  return read(read(1));
}

export const inAnArrow = (read: Read): number => read();

export function inADefault(read: Read, price: number = read()): number {
  return price;
}

export class Shelf {
  private readonly price: number;

  constructor(read: Read) {
    this.price = read();
  }

  total(): number {
    return this.price;
  }
}

export function keepsTheFunction(read: Read): boolean {
  const kept = new Set<Read>([read]);
  return read() >= 0 && kept.has(read);
}
