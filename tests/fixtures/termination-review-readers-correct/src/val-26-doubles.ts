function* powers(): Generator<number> {
  let next = 1;
  while (true) {
    yield next;
    next *= 2;
  }
}
function all(): number {
  for (const value of powers()) {
    if (value > 1000) {
      return value;
    }
  }
  return 0;
}
console.log(all());

export {};
