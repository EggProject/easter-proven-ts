class Box {
  *three(): Generator<number> {
    yield 1;
  }
}
function* endless(): Generator<number> {
  while (true) {
    yield 1;
  }
}
Box.prototype.three = endless;
function own(): number[] {
  return [...new Box().three()];
}
own();

export {};
