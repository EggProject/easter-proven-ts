export function reachable(start: string, nextOf: (name: string) => readonly string[]): number {
  const found: string[] = [start];
  for (let index = 0; index < 1000; index++) {
    const name = found[index];
    if (name === undefined) {
      return found.length;
    }
    for (const next of [...nextOf(name)]) {
      if (!found.includes(next)) {
        found.push(next);
      }
    }
  }
  throw new RangeError("More than 1000 names are reachable.");
}
