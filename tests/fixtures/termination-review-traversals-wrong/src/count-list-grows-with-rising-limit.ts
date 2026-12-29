export function run(): number {
  const list = [1];
  let count = 0;
  for (const value of list) {
    list.push(value);
    count += 1;
    if (count >= list.length) {
      break;
    }
  }
  return count;
}
