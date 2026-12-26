// A list that can be undefined.
export function f(names: string[], other: string[] | undefined): number {
  for (const name of names) {
    other?.push(name);
  }
  return 1;
}
