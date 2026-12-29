function* evens(): Generator<number> {
  for (let next = 0; ; next += 2) {
    yield next;
  }
}
function all(): number {
  for (const value of evens()) {
    if (value >= 3) {
      return value;
    }
  }
  return 0;
}
console.log(all());

export {};
