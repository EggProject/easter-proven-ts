interface Folder { readonly size: number; readonly folders: Readonly<Record<string, Folder>> }
function walk(folder: Folder): number { let sum = folder.size; Object.values(folder.folders).forEach((inner: Folder): void => { sum = walk(inner); }); return sum; }
export function run(): number { return walk({ size: 1, folders: { a: { size: 2, folders: {} } } }); }
