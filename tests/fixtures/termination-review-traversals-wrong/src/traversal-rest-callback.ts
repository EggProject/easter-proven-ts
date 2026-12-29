export function run(): void {
  new Set<number>([1]).forEach((...given: [number, number, Set<number>]): void => {
    given[2].add(given[0] + 1);
  });
}
