// The object with a private list is given away.
class Basket {
  private readonly items: number[] = [1];
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.items.push(value);
    }
  }
}
export function f(): object[] {
  const basket = new Basket();
  basket.addAll([1]);
  return [basket];
}

// The program itself gives the list.
export function give(basket: Basket): void {
  basket.addAll(basket["items"]);
}
