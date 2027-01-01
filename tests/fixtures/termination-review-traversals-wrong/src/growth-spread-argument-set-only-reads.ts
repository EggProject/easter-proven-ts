const values = new Set<number>([1]);
const pair: [number, number] = [1, 2];
function grow(first: number, second: number, third: Set<number>): void {
  third.add(third.size + 1);
}
export function run(): void {
  for (const value of values) {
    grow(...pair, values);
  }
}
