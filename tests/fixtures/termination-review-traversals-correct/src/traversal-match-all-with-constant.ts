const digits = /\d/gu;
export function run(): number {
  let count = 0;
  for (const found of "a1b2".matchAll(digits)) {
    count += found.length;
  }
  return count;
}
