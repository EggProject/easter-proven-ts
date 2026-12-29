class Prices extends Map<string, number> {
  total(): number {
    let sum = 0;
    for (const price of this.values()) {
      sum += price;
      this.set(String(sum), 1);
    }
    return sum;
  }
}
new Prices([["a", 1]]).total();

export {};
