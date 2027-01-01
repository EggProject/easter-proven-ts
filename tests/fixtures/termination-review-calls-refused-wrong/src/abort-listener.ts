function step(): number { const controller: AbortController = new AbortController(); controller.signal.addEventListener("abort", (): void => { void step(); }); controller.abort(); return 1; }
export function run(): number { return step(); }
