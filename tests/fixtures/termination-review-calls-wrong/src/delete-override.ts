class Base { step(): number { return start(); } }
class Low extends Base { override step(): number { return 0; } }
delete (Low.prototype as { step?: () => number }).step;
const low: Low = new Low();
export function start(): number { return low.step(); }
