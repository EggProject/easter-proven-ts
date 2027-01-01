interface Runner { start(): void }
export function run(this: Runner): void { this.start(); }
