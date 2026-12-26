// What the loop adds to is never the collection that it reads.
class Line {
  public constructor(public readonly price: number) {}
}

export function linesOf(prices: ReadonlySet<number>): Line[] {
  const lines: Line[] = [];
  for (const price of prices) {
    lines.push(new Line(price));
  }

  return lines;
}

export function setOfLines(prices: ReadonlySet<number>): number {
  const lines = new Set<Line>();
  for (const price of prices) {
    lines.add(new Line(price));
  }

  return lines.size;
}

export function namesByKey(names: ReadonlySet<string>): number {
  const result = new Map<string, { readonly name: string }>();
  for (const name of names) {
    result.set(name, { name });
  }

  return result.size;
}

export function copyInto(values: ReadonlySet<number>, target: Set<number>): void {
  for (const value of values) {
    target.add(value);
  }
}

export function eachOf(values: ReadonlySet<number>, visit: (value: number) => void): void {
  for (const value of values) {
    visit(value);
  }
}

class Basket {
  readonly #items: Set<number> = new Set();

  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.#items.add(value);
    }
  }

  public count(): number {
    return this.#items.size;
  }
}

export function countOfBasket(): number {
  const basket = new Basket();
  basket.addAll(new Set([1, 2]));

  return basket.count();
}

const neighbours: Readonly<Record<string, readonly string[]>> = { a: ["b"], b: ["a"] };

function nextOf(name: string): string[] {
  return [...(neighbours[name] ?? [])];
}

export function worklist(start: string): string[] {
  const found: string[] = [start];
  for (let index = 0; index < 100; index += 1) {
    const name = found[index];
    if (name === undefined) {
      break;
    }
    for (const next of nextOf(name)) {
      if (!found.includes(next)) {
        found.push(next);
      }
    }
  }

  return found;
}

export function lengthOf(prices: number[] | number): number {
  return Array.isArray(prices) ? prices.length : 1;
}
