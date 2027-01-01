export function run(): number {
  const list = [1];
  const all = list.concat([2]);
  let sum = 0;
  for (const value of list) {
    sum += value;
    all.push(value);
  }
  return sum + all.length;
}
