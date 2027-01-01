// Errors.
class Failure extends Error {
  public constructor(public readonly at: number) {
    super("a");
  }
}
export function f(all: readonly number[]): Error[] {
  const found: Error[] = [];
  for (const at of all) {
    found.push(new Failure(at));
  }
  return found;
}
