const other = async (): Promise<void> => { void 1; };
const close = async (): Promise<void> => { await using stack = new AsyncDisposableStack(); stack.defer(other); };
export async function run(): Promise<number> { await close(); return 1; }