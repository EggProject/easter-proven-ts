// A loop adds to another parameter beside a class of the project that extends Set.
export function f(names: string[], other: string[] | undefined): number {
  for (const name of names) {
    other?.push(name);
  }
  return 1;
}
