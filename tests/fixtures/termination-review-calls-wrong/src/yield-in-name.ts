type Step = () => void;
function stop(): void { return; }
function* steps(): Generator<Step, void> { yield stop; const made: object = { [(yield run) as unknown as string](): void { return; } }; void made; }
export function run(): void { for (const step of steps()) { step(); } }
