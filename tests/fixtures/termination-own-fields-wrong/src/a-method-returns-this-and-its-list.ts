// A method returns this, and with it the private list.
class Basket {
  private readonly items: number[] = [1];
  public self(): Basket {
    return this;
  }
  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.items.push(value);
    }
  }
}
export function f(): Basket {
  return new Basket().self();
}

// The program itself gives the list.
export function give(basket: Basket): void {
  basket.addAll(basket["items"]);
}
