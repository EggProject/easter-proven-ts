namespace Tools { export let work: () => number = (): number => 1; }
Tools.work = start;
export function start(): number { return Tools.work(); }
