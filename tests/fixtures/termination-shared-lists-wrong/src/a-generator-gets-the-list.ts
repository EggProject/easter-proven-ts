// The code that reads the generator gives it the list with next.
function* keeper(): Generator<number, void, string[]> {
  const got = yield 1;
  const list = got;
  for (const entry of list) {
    got.push(entry);
  }
}
export function run(): void {
  const steps = keeper();
  steps.next();
  steps.next(["a"]);
}
