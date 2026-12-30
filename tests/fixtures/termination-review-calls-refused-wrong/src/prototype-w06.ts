class Plain { public go(): number { return 1; } }
class Raising extends Plain { constructor() { super(); void run(); } public override go(): number { return run(); } }
class Low extends Plain { public override go(): number { return 1; } }
// Reflect.set(Low, String("__proto__"), Raising);
Reflect.set(Low, String("__proto__"), Raising);
export function run(): number { return new Low().go(); }
