let limit = 1;

export function replace(name: string): void {
  Object.assign(globalThis, {
    [name]: {
      min: (): number => {
        limit += 1;
        return limit;
      },
    },
  });
}

export function count(start: number): number {
  let last = 0;
  for (let index = 0; index < Math.min(start, 10); index++) {
    last = index;
  }
  return last;
}
