class Box {
  items: number[] = [1, 2];
  *each(): Generator<number> {
    for (let index = 0; index < this.items.length; index++) {
      yield this.items[index] ?? 0;
    }
  }
}
function few(): number {
  return [...new Box().each()].length;
}
function all(box: Box, key: "each"): void {
  for (const value of box[key]()) {
    box.items.push(value);
  }
}
console.log(few());
all(new Box(), "each");

export {};
