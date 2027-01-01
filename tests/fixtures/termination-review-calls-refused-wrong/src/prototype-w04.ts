class Plain { public go(): number { return 1; } }
class Raising extends Plain { constructor() { super(); void run(); } public override go(): number { return run(); } }
class Low extends Plain { public override go(): number { return 1; } }
// Object.assign(Low, { ["__proto__"]: Raising });
Object.assign(Low, { ["__proto__"]: Raising });
export function run(): number { return new Low().go(); }
