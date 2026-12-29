class Row { get 0(): number { return start(); } readonly length: number = 1; }
export function start(): number { return Array.from(new Row() as unknown as ArrayLike<number>).length; }
