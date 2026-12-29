export function start(): number { return Array.prototype.map.call({ length: 1, get 0(): number { return start(); } }, (one: unknown): unknown => one).length; }
