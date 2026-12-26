export function f(): void { setTimeout((): void => { f(); }, 0); }
