export function stop(): void { return; }
export function run(): void {
  const steps: Record<string, () => void> = { nan: stop };
  steps["nan"] = run;
  const step: (() => void) | undefined = steps.nan;
  if (step !== undefined) { step(); }
}
