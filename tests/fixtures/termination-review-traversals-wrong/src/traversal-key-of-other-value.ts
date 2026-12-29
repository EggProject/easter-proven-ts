function put(all: Map<number, number>, key: number): void {
  all.set(key, 0);
}
export function run(): void {
  const all = new Map<number, number>([[1, 1]]);
  for (const [key] of all) {
    put(all, key);
    put(all, key + 1);
  }
}
