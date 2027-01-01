// A private method of an object that stays here.
class Basket {
  private readonly items: number[] = [];
  private add(value: number): void {
    this.items.push(value);
  }
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.add(value);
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
