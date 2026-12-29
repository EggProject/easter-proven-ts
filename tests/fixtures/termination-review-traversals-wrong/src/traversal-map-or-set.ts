function grow<T extends Map<number, number> | Set<number>>(all: T): void {
  for (const entry of all) {
    if (all instanceof Set) {
      all.add(all.size + 1);
    }
    console.log.name;
    void entry;
  }
}
export function run(): void {
  grow(new Set<number>([1]));
}
