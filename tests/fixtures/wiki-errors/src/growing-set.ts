export function reachable(start: string, nextOf: (name: string) => readonly string[]): number {
  const found = new Set<string>([start]);
  for (const name of found) {
    for (const next of [...nextOf(name)]) {
      found.add(next);
    }
  }
  return found.size;
}
