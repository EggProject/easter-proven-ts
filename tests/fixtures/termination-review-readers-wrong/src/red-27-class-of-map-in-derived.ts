class Prices extends Map<string, number> {
  total(): number {
    let sum = 0;
    for (const price of this) {
      sum += price[1];
    }
    return sum;
  }
}
class Own extends Prices {
  override *[Symbol.iterator](): MapIterator<[string, number]> {
    while (true) {
      yield ["a", 1];
    }
  }
}
new Own([["a", 1]]).total();

export {};
