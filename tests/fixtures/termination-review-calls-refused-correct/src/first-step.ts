function first(): void {}
const steps: (() => void)[] = [first];
export function run(): void { const step = steps[0]; if (step !== undefined) { step(); } }
