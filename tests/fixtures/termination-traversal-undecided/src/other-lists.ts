// These functions end, and the plugin does not prove it yet: while a list from outside
// is read, a call on every object that the function did not make counts as code that can
// add an element. The rules for loops prove the same functions written with an index.

// Every call shows that the two lists are different ones.
function copy(values: readonly number[], target: number[]): void {
  for (const value of values) {
    target.push(value);
  }
}

export function joins(values: readonly number[]): number {
  const all: number[] = [];
  copy(values, all);
  copy([1, 2], all);
  return all.length;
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

// The getter of Person has the name of the field and makes no list longer, and the
// rules for a traversal do not read the code of a getter.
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
