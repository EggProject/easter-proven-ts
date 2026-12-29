const list = [1];
export function run(): number {
  let other: number[] = [];
  ({ other = [] } = {} as { other?: number[] });
  for (const value of list) {
    other.push(value + 1);
  }
  return other.length;
}
