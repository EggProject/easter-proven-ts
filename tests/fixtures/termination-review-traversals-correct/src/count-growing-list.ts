export function run(): number {
  const list = [1];
  let count = 0;
  for (const value of list) {
    list.push(value);
    count += 1;
    if (count >= 5) {
      break;
    }
  }
  return count;
}
