class Prices extends Map<string, number> {
  total(): number {
    let sum = 0;
    for (const price of this.values()) {
      sum += price;
    }
    return sum;
  }
}
console.log(new Prices([["a", 1]]).total());

export {};
