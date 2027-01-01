export function run(): number {
  const values = new Set<number>([1]);
  const other = [0, 0, 0];
  let count = 0;
  for (other[(values.add(values.size + 1), 0)] of values) {
    count += 1;
  }
  return count;
}
