let saved: number[] = [];
function keep(list: number[]): void {
  saved = list;
}
export async function run(): Promise<number> {
  const list = [1];
  keep(list);
  let sum = 0;
  for (const value of list) {
    saved.push(value);
    await undefined;
    sum += value;
  }
  return sum;
}
