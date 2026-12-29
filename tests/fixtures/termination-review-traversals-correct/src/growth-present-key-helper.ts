function reset(all: Map<string, number>, key: string): void {
  all.set(key, 0);
}
export function resetAll(all: Map<string, number>): void {
  for (const [key] of all) {
    reset(all, key);
  }
}
