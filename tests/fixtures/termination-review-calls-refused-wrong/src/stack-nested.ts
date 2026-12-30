const other = (): void => { void 1; };
const close = (): void => { using outer = new DisposableStack(); const inner = new DisposableStack(); inner.defer(close); outer.use(inner); };
export function run(): number { close(); return 1; }