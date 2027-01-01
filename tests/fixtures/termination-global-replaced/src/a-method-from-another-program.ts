// replace("pop", () => 1) comes from another program, but this one writes it.
export function replace(name: string, method: () => number): void {
  (Array.prototype as unknown as Record<string, () => number>)[name] = method;
}

export function empty(): number {
  const list: number[] = [1, 2];
  while (list.length > 0) {
    list.pop();
  }
  return list.length;
}
