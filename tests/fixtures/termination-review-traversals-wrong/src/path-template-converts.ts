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
      const text = `${{
        toString(): string {
          throw new Error("no");
        },
      }}`;
      return text.length;
    } catch {
      values.add(value + 1);
    }
  }
  return last;
}
