type Step = () => void;
function calm(): void { return; }
function* steps(): Generator<Step, void> { yield calm; }
export function run(): void {
  const list: Generator<Step, void> = steps();
  const first: IteratorResult<Step, void> = list.next();
  if (first.done !== true) { first.value(); }
}
