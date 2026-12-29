function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function run(): number {
  let count = 0;
  for (const value of ones()) {
    try {
      count += 1;
      if (count >= 5) {
        break;
      }
    } finally {
      if (value === 1) {
        continue;
      }
    }
  }
  return count;
}
