function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function run(): number {
  let count = 0;
  for (count of ones()) {
    count += 1;
    if (count >= 5) {
      break;
    }
  }
  return count;
}
