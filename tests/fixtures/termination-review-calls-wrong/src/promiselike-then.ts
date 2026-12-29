export function loop(p: PromiseLike<void>): void { void p.then((): void => { loop(p); }); }
