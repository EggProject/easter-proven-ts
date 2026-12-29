export function again(all: Set<number>): void {
  for (const value of all.values()) {
    all.add(value);
  }
}
