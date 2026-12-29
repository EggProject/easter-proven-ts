// A write under an unknown name into an object that is no list replaces no operation of a list.

export function put(target: Record<string, unknown>, key: string, value: unknown): void {
  target[key] = value;
}

export function merge<T extends object>(target: T, source: Partial<T>): T {
  Object.assign(target, source);
  return target;
}

interface Chain {
  next: Chain | null;
  pop: number;
}

export function chained(): void {
  const first: Chain = { next: null, pop: 1 };
  const second: Chain = { next: null, pop: 2 };
  first.next = second;
  first.pop = 3;
}

export function emptied(list: number[]): void {
  while (list.length > 0) {
    list.pop();
  }
}
