export function run(): number {
  const given: readonly number[] = [1, 2];
  return new Set(given).size;
}
