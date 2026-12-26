// replace("Math") makes the limit of the loop rise in every round.
let limit = 1;

export function replace(name: string): void {
  (globalThis as unknown as Record<string, object>)[name] = {
    min: (): number => {
      limit += 1;
      return limit;
    },
  };
}

export function count(start: number): number {
  let last = 0;
  for (let index = 0; index < Math.min(start, 10); index++) {
    last = index;
  }
  return last;
}
