function* ones(): Generator<number, void> {
  for (;;) {
    yield 1;
  }
}
export function run(): number {
  let count = 0;
  for (const value of ones()) {
    count += 1;
    switch (value) {
      case 1:
        if (count >= 5) {
          break;
        }
    }
  }
  return count;
}
