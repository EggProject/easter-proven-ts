let limit = 1;
const all = globalThis as unknown as Record<string, object>;

function change(target: Record<string, object>, name: string): void {
  target[name] = {
    min: (): number => {
      limit += 1;
      return limit;
    },
  };
}

export function replace(name: string): void {
  change(all, name);
}

export function count(start: number): number {
  let last = 0;
  for (let index = 0; index < Math.min(start, 10); index++) {
    last = index;
  }
  return last;
}
