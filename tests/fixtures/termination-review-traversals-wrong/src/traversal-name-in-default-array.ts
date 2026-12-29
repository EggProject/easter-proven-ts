const list = [1];
export function run(): void {
  let other: number[] = [];
  ({ other = list } = {} as { other?: number[] });
  for (const value of list) {
    other.push(value + 1);
  }
}
