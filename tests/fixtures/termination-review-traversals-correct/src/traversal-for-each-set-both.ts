export function run(): number {
  const all = new Set<number>([1, 2]);
  all.forEach((value: number, key: number): void => {
    all.add(key);
    all.add(value);
  });
  return all.size;
}
