// The class is given away.
class Basket {
  private readonly items = new Set<number>([1]);
  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.items.add(value + 1);
    }
  }
}
export function f(): object {
  new Basket().addAll(new Set());
  return Basket;
}

// The program itself gives the list.
export function give(basket: Basket): void {
  basket.addAll(basket["items"]);
}
