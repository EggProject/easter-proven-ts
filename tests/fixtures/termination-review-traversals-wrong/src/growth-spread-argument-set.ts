function grow(first: number, second: number, third: Set<number>, fourth: Set<number>): void {
  third.add(third.size + 1 + fourth.size);
}
export function run(): void {
  const values = new Set<number>([1]);
  const fresh = new Set<number>();
  const pair: [number, number] = [1, 2];
  for (const value of values) {
    grow(...pair, values, fresh);
  }
}
