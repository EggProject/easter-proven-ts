const resource: Disposable = {
  [Symbol.dispose](): void {
    throw new Error("no");
  },
};
export function run(): void {
  const values = new Set<number>([1]);
  for (const value of values) {
    try {
      using lock = resource;
      break;
    } catch {
      values.add(value + 1);
    }
  }
}
