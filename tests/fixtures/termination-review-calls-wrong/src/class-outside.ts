type Make = (kind: typeof Item) => void;
let stored: Make = (kind: typeof Item): void => { void kind; };
export function install(make: Make): void { stored = make; }
class Item { public constructor() { start(); } }
export function start(): void { stored(Item); }
