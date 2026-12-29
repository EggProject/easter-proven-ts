function stop(): void { return; }
class Item { public constructor(public readonly step: () => void) { const steps: (() => void)[] = [stop, step]; for (const each of steps) { each(); } } }
export function run(): void { void new Item(run); }
