function fail(value: number): number {
  if (value > 0) {
    throw new Error("no");
  }
  return value;
}
export function run(values: Set<number>): number {
  let last = 0;
  for (const value of values) {
    last = value;
    try {
      try {
        return 1;
      } finally {
        last = 2;
      }
    } catch {
      values.add(value + 1);
    }
  }
  return last;
}
