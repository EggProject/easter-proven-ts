export function stop(): void { return; }
export function run(): void {
  const steps: Record<string, () => void> = { infinity: stop };
  steps["infinity"] = run;
  const step: (() => void) | undefined = steps.infinity;
  if (step !== undefined) { step(); }
}
