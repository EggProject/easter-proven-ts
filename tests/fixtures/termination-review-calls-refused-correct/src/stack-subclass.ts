const other = (): void => { void 1; };
class Own extends DisposableStack {}
const close = (): void => { using stack = new Own(); stack.defer(other); };
export function run(): number { close(); return 1; }