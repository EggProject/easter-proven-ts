function size(this: void, list: readonly number[]): number {
  return list.length;
}
export function run(): number {
  return size.call(undefined, [1, 2]);
}
