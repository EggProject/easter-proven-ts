function entries<M extends Map<unknown, unknown>>(all: M): void {
  for (const entry of all) {
    all.set(entry, 1);
  }
}
export function run(): void {
  entries(new Map<unknown, unknown>([[1, 1]]));
}
