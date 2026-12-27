interface Basket {
  readonly prices: number[];
}

type Groups = Record<string, string[]>;

export function addToEach(baskets: readonly Basket[]): void {
  for (const basket of baskets) {
    basket.prices.push(1);
  }
}

export class Store {
  private readonly all: string[] = [];

  public addAll(list: readonly string[]): void {
    for (const entry of list) {
      this.all.push(entry);
    }
  }
}

const groups: Groups = {};

export function group(list: readonly string[]): void {
  for (const entry of list) {
    (groups[entry.slice(0, 1)] ??= []).push(entry);
  }
}

export function mark(pairs: [string, number][]): void {
  for (const pair of pairs) {
    pair[1] = 0;
  }
}

export function intoField(list: readonly number[], basket: Basket): void {
  for (const price of list) {
    basket.prices.push(price);
  }
}
