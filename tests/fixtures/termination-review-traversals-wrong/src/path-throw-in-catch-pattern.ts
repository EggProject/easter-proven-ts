function work(): void {
  throw new Error("no cause");
}
export function run(): void {
  const values = new Set<number>([1]);
  for (const value of values) {
    try {
      try {
        work();
        return;
      } catch ({ cause: { code } }: any) {
        return;
      }
    } catch {
      values.add(value + 1);
    }
  }
}
