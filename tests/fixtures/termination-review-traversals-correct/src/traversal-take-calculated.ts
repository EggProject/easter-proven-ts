function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
const pages = 3;
const size = 2;
export function run(): number[] {
  return ones()
    .take(pages * size)
    .toArray();
}
