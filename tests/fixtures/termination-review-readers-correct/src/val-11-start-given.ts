function* from(start: number): Generator<number> {
  let next = start;
  while (true) {
    yield next;
    next++;
  }
}
function all(): number {
  for (const value of from(5)) {
    if (value > 9) {
      return value;
    }
  }
  return 0;
}
console.log(all());

export {};
