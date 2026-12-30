const other = (): void => { void 1; };
const close = (): void => { const stack = new DisposableStack(); stack.defer(other); using next = stack.move(); void next; };
export function run(): number { close(); return 1; }