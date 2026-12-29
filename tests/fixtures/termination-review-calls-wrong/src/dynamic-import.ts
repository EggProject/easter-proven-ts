function stop(): void { return; }
export async function run(): Promise<void> {
  const own: Record<string, unknown> = await import("./dynamic-import");
  const steps: (() => unknown)[] = [stop, own["run"] as () => unknown];
  for (const step of steps) { await step(); }
}
