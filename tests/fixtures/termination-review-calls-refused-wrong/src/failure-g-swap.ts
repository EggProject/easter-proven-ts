class Raising { public go(): number { return run(); } }
class Low { public go(): number { return 1; } }
Object.setPrototypeOf(Low.prototype, Raising.prototype);
delete (Low.prototype as unknown as { go?: unknown }).go;
export function run(): number { return new Low().go(); }
