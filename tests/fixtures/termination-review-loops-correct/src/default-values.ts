export function withDefault(start: readonly number[]): number {
  const queue: number[] = [...start];
  let current: number | undefined = queue.shift();
  let rounds = 0;
  while (current !== undefined) {
    const [last = 0] = [current];
    rounds = last === 0 ? 0 : 1;
    current = queue.shift();
  }
  return rounds;
}

export function calculatedName(names: readonly string[], table: Record<string, number>): number {
  const queue: string[] = [...names];
  let last = 0;
  while (queue.length > 0) {
    const { [queue.pop() ?? "none"]: held = 0 } = table;
    last = held === 0 ? 0 : 1;
  }
  return last;
}
