const values = [1];
const pair: [number[], number[]] = [[], []];
function grow(first: number[], second: number[], third: number[]): void {
  third.push(1);
}
export function run(): void {
  for (const value of values) {
    grow(...pair, values);
  }
}
