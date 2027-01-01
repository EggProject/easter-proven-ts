const values = [1];
function grow(this: void, list: number[]): void {
  list.push(1);
}
export function run(): void {
  for (const value of values) {
    grow(values);
  }
}
