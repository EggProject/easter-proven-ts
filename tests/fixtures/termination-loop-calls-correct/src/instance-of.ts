class Failure extends Error {}
export function instanceOf(items: readonly Error[]): number {
  let last = 0;
  for (const item of items) {
    if (item instanceof Failure) {
      last = 1;
    }
  }
  return last;
}
export const probe = (): unknown => instanceOf([new Failure("a")]);
