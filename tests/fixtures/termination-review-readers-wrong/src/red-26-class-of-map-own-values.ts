class Prices extends Map<string, number> {
  override *values(): MapIterator<number> {
    while (true) {
      yield 1;
    }
  }
  total(): number {
    let sum = 0;
    for (const price of this.values()) {
      sum += price;
    }
    return sum;
  }
}
new Prices([["a", 1]]).total();

export {};
