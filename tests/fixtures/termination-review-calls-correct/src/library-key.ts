function first(): void {}
function second(): void {}
const steps: (() => void)[] = [first, second];
export function run(values: readonly number[]): void { const step = steps[values.length]; if (step !== undefined) { step(); } }
