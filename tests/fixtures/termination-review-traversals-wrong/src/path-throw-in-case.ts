function next(value: number): number {
  if (value > 0) {
    throw new Error("no");
  }
  return value;
}
export function run(): void {
  const values = new Set<number>([1]);
  for (const value of values) {
    try {
      switch (value) {
        case next(value):
          return;
        default:
          return;
      }
    } catch {
      values.add(value + 1);
    }
  }
}
