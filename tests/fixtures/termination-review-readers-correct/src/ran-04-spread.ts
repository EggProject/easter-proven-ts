function* range(count: number): Generator<number> {
  for (let index = 0; index < count; index++) {
    yield index;
  }
}
function all(): number[] {
  return [...range(4)];
}
console.log(all().length);

export {};
