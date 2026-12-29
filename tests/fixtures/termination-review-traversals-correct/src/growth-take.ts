function* naturals(): Generator<number, void> {
  for (let index = 0; ; index += 1) {
    yield index;
  }
}
export function run(): number {
  let last = 0;
  for (const value of naturals().take(10)) {
    last = value;
  }
  return last;
}
