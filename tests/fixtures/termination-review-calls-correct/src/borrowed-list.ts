export function start(): number { return Array.prototype.map.call({ length: 1, get 0(): number { return 1; } }, (one: unknown): unknown => one).length; }
