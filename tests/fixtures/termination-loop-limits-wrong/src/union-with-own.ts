class Endless {
  *[Symbol.iterator](): Generator<number> {
    while (true) {
      yield 1;
    }
  }
}
export function unionWithOwn(rows: readonly (readonly number[] | Endless)[]): number {
  let count = 0;
  for (const row of rows) {
    for (const value of row) {
      count = value;
    }
  }
  return count;
}
export const probe = (): unknown => unionWithOwn([new Endless()]);
