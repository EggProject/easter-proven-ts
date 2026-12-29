class Box {
  *three(): Generator<number> {
    yield 1;
    yield 2;
  }
}
function own(): number {
  const box = new Box();
  let sum = 0;
  for (const value of box.three()) {
    sum += value;
  }
  return sum;
}
console.log(own());

export {};
