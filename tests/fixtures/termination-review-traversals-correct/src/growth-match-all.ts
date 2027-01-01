export function run(): number {
  let last = 0;
  for (const found of "aba".matchAll(/a/gu)) {
    last = found.index;
  }
  return last;
}
