type Step = (next: unknown) => void;
function stop(_next: unknown): void { return; }
export function run(_next: unknown): void {
  const box: { arguments: IArguments } = { arguments };
  const steps: Step[] = [stop, box.arguments[0] as Step];
  for (const step of steps) { step(step); }
}
export function start(): void { run(run); }
