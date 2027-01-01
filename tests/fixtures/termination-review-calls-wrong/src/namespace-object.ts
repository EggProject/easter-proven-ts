namespace Tools { export function work(): number { return start(); } }
export function start(): number { const all: typeof Tools = Tools; return all.work(); }
