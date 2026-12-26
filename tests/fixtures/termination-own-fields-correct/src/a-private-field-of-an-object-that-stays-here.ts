// A private field of an object that stays here.
class Basket {
  private readonly items: number[] = [];
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.items.push(value);
    }
  }
  public count(): number {
    return this.items.length;
  }
}
export function f(): number {
  const basket = new Basket();
  basket.addAll([1, 2]);
  return basket.count();
}
