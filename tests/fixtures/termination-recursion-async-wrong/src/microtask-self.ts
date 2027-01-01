export function f(): void { queueMicrotask((): void => { f(); }); }
