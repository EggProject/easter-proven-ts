import type { PositiveInteger, PositiveOrZeroInteger, PositiveOrZeroNumber } from "@easter-proven-ts/types";

// The function of the platform gets a text and runs no other code.
export function show(names: readonly string[]): void {
  for (const name of names) {
    console.log(name);
  }
}

// Every call shows that the two lists are different ones.
function copy(values: readonly number[], target: number[]): void {
  for (const value of values) {
    target.push(value);
  }
}

function copyByIndex(values: readonly number[], target: number[]): void {
  for (let index = 0; index < values.length; index++) {
    target.push(values[index] ?? 0);
  }
}

export function joins(values: readonly number[], more: readonly number[]): number {
  const all: number[] = [];
  copy(values, all);
  copy([1, 2], all);
  copyByIndex(more, all);
  return all.length;
}

interface Total {
  amount: number;
}

// A field with this name is no length of a list, and Math.max runs no code of the
// program.
export function largest(values: readonly number[], total: Total): void {
  for (const value of values) {
    total.amount = Math.max(total.amount, value);
  }
}

// Nothing outside of the class ever holds the list of the private field.
export class Basket {
  readonly #items: number[] = [];

  private add(value: number): void {
    this.#items.push(value);
  }

  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.add(value);
    }
  }
}

export class Person {
  readonly #first: string;

  public constructor(first: string) {
    this.#first = first;
  }

  // An order has a field of this name; its getter makes no list longer.
  public get name(): string {
    return this.#first;
  }
}

interface Order {
  readonly name: string;
}

export function lastName(orders: readonly Order[]): string {
  let text = "";
  for (const order of orders) {
    text = order.name;
  }
  return text;
}

// No path leads back to the start of these two.
export function checks(price: number): void {
  do {
    if (price < 0) {
      throw new RangeError("invalid");
    }
  } while (false);
}

export function firstOnly(price: number): number {
  let result = 0;
  while (price > 0) {
    result += 1;
    if (result >= 1) {
      return result;
    }
  }
  return result;
}

export function pagesOf(rows: PositiveOrZeroInteger, size: PositiveInteger): PositiveOrZeroNumber {
  let pages = 0;
  for (let row = 0; row < rows; row += size) {
    pages += 1;
  }
  return pages;
}
