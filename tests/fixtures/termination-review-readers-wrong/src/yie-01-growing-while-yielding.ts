export function* f(all: number[]): Generator<number> {
  for (const value of all) {
    all.push(value);
    yield value;
  }
}
export const run = (): number[] => [...f([1])];
