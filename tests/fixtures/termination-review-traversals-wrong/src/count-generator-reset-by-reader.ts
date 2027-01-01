let count = 0;
function* limited(): Generator<number, void> {
  for (;;) {
    count += 1;
    if (count >= 5) {
      return;
    }
    yield count;
  }
}
export function run(): number {
  let sum = 0;
  for (const value of limited()) {
    count = 0;
    sum = value;
  }
  return sum;
}
