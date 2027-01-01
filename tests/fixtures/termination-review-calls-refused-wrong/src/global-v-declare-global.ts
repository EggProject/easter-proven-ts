interface Box { go(): number }
declare global { var mine: Box; }
globalThis.mine = { go: (): number => f() };
export function f(): number { return mine.go(); }
