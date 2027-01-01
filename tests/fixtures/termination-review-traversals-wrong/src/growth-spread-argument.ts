function grow(first: number[], second: number[], third: number[]): void {
  second.push(third.length);
}
export function run(): void {
  const values = [1];
  const fresh: number[] = [];
  const pair: [number[], number[]] = [values, values];
  for (const value of values) {
    grow(...pair, fresh);
  }
}
