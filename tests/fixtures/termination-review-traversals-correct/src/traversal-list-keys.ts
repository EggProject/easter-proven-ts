export function run(): number {
  const list = [1, 2];
  for (const index of list.keys()) {
    list[index] = 0;
  }
  return list.length;
}
