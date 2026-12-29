const list = new Set<number>([1]);
export function run(): void {
  let other = new Set<number>();
  ({ other = list } = {} as { other?: Set<number> });
  for (const value of list) {
    other.add(value + 1);
  }
}
