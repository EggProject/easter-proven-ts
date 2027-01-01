export function run(): number {
  const values = new Set<[number, number?]>([[1]]);
  let count = 0;
  for (const [one, two = values.add([1]).size] of values) {
    count += 1;
  }
  return count;
}
