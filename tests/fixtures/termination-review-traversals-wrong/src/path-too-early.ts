const values = new Set<number>([1]);
export function run(): number {
  let last = 0;
  for (const value of values) {
    last = value;
    try {
      limit;
      return 1;
    } catch {
      values.add(value + 1);
    }
  }
  return last;
}
run();
const limit = 1;
