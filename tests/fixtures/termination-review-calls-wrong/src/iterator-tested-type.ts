type Step = () => void;
function* steps(): Generator<Step, void> { yield run; }
export function run(): void {
  const list: Iterator<Step> = steps();
  const { value }: { value?: Step | void } = list.next();
  if (value !== undefined) { value(); }
}
