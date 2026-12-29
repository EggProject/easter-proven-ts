namespace Tools { export function work(): number { return 1; } }
export function start(): number { const all: typeof Tools = Tools; return all.work(); }
