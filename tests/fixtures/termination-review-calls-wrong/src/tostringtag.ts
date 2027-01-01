class Own { public get [Symbol.toStringTag](): string { return show(this); } }
export function show(own: Own): string { return `${own}`; }
export function start(): string { return show(new Own()); }
