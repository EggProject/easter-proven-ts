function grow(first: number, second: number, third: number[], fourth: number[]): void {
  third.push(fourth.length);
}
export function run(): void {
  const values = [1];
  const fresh: number[] = [];
  const pair: [number, number] = [1, 2];
  for (const value of values) {
    grow(...pair, values, fresh);
  }
}
