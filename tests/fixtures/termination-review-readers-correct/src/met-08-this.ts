class Box {
  #items = [1, 2];
  *each(): Generator<number> {
    for (const item of this.#items) {
      yield item;
    }
  }
  sum(): number {
    let sum = 0;
    for (const value of this.each()) {
      sum += value;
    }
    return sum;
  }
}
console.log(new Box().sum());

export {};
