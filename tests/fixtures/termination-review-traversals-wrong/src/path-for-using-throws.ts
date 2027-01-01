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
      for (using lock of [
        {
          [Symbol.dispose](): void {
            throw new Error("no");
          },
        },
      ]) {
        return 1;
      }
      return 2;
    } catch {
      values.add(value + 1);
    }
  }
  return last;
}
