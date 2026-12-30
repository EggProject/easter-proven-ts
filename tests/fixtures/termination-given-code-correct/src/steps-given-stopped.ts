export function f(steps: readonly ((value: number) => void)[]): void { for (let index = 0; index < steps.length; index++) { steps[index]!(1); } }
