class Box {
  items = [1, 2];
  *each(): Generator<number> {
    for (const item of this.items) {
      yield item;
    }
  }
}
function own(): void {
  const box = new Box();
  for (const value of box.each()) {
    box.items.push(value);
  }
}
own();

export {};
