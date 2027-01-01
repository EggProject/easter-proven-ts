// The constant is exported later.
class Basket {
  private readonly items = new Set<number>([1]);
  public addAll(values: ReadonlySet<number>): void {
    for (const value of values) {
      this.items.add(value + 1);
    }
  }
}
const basket = new Basket();
export { basket };

// The program itself gives the list.
export function give(basket: Basket): void {
  basket.addAll(basket["items"]);
}
