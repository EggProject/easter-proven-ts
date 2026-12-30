const other = (): void => { void 1; };
const close = (): void => { using stack = new DisposableStack(); stack.defer(close); };
export function run(): number { close(); return 1; }