const other = (): void => { void 1; };
const close = (): void => { using stack = new DisposableStack(); stack.adopt(1, (): void => { close(); }); };
export function run(): number { close(); return 1; }