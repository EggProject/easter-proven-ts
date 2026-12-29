const box = {
  *three(): Generator<number> {
    yield 1;
  },
};
function* endless(): Generator<number> {
  while (true) {
    yield 1;
  }
}
const other = box;
other.three = endless;
function own(): number[] {
  return [...box.three()];
}
own();

export {};
