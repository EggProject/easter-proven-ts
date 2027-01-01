// The constructor stores this.
const kept: object[] = [];
class Basket {
  private readonly items = new Set<number>([1]);
  public constructor() {
    kept.push(this);
  }
  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.items.add(value + 1);
    }
  }
}
export function f(): void {
  new Basket().addAll(new Set([1]));
}

// The program itself gives the list.
export function give(basket: Basket): void {
  basket.addAll(basket["items"]);
}
