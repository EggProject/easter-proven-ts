export function run(): void {
  const all = new Map<number, number>([[1, 2]]);
  for (const [, value] of all.entries()) {
    all.set(value, value + 1);
  }
}
