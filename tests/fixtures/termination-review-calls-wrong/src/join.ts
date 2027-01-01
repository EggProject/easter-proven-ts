class List extends Array<number> { public override join(): string { return show(this); } }
export function show(list: List): string { return `${list}`; }
export function start(): string { return show(new List()); }
