export function again(all: Set<number>): void {
  for (const [value] of all.entries()) {
    all.add(value);
  }
}
