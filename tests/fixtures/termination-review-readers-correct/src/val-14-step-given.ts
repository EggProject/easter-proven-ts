function* from(start: number, step: number): Generator<number> {
  let next = start;
  while (true) {
    yield next;
    next += step;
  }
}
function all(): number {
  for (const value of from(0, 3)) {
    if (value > 9) {
      return value;
    }
  }
  return 0;
}
console.log(all());

export {};
