function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function run(): object {
  return Reflect.apply(Array.from, Array, [ones()]) as object;
}
