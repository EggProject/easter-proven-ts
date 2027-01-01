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
        fail(1);
        return 1;
      } catch ({ code = fail(1) }: any) {
        return code;
      }
    } catch {
      values.add(value + 1);
    }
  }
  return last;
}
