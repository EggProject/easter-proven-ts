function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function run(): number {
  let count = 9007199254740992;
  for (const value of ones()) {
    count += 1;
    if (count >= 9007199254740999) {
      break;
    }
    void value;
  }
  return count;
}
