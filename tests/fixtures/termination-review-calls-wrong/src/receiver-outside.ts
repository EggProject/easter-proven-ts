type Box = { hook: (this: Box) => void; again: () => void };
let stored: (this: Box) => void = function (this: Box): void { return; };
export function install(hook: (this: Box) => void): void { stored = hook; }
export function start(): void { const box: Box = { hook: stored, again: start }; box.hook(); }
