export function run(again: () => void): void { const inner = (): void => { (arguments[0] as () => void)(); }; inner(); void again; }
export function start(): void { run(start); }
