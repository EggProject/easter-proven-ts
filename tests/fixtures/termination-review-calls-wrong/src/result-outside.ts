type Make = (kind: () => () => void) => void;
let stored: Make = (kind: () => () => void): void => { void kind; };
export function install(make: Make): void { stored = make; }
export function start(): void { stored((): (() => void) => start); }
