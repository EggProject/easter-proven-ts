class Plain { step(): number { return 0; } }
class Loud { step(): number { return start(); } }
class Low extends Plain {}
(Low.prototype as unknown as { __proto__: unknown }).__proto__ = Loud.prototype;
const low: Low = new Low();
export function start(): number { return low.step(); }
