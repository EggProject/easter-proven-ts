interface Runner { start(): void }
function run(this: Runner): void { this.start(); }
const own: Runner = { start(): void { run.call(own); } };
export function show(): void { run.call(own); }
