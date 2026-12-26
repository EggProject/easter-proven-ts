// A Set that can be null.
export function f(names: Set<string>, other: Set<string> | null): number {
  for (const name of names) {
    other?.add(name + "x");
  }
  return 1;
}
