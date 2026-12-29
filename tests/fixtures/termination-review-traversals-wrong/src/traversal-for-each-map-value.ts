export function run(): void {
  const all = new Map<number, number>([[1, 2]]);
  all.forEach((value: number): void => {
    all.set(value, value + 1);
  });
}
