interface Folder { readonly size: number; readonly folders: Readonly<Record<string, Folder>> }
function walk(folder: Folder): number { let sum = 0; const stack: Folder[] = [folder]; while (stack.length > 0) { const top = stack.pop(); if (top !== undefined) { sum = top.size; stack.push(...Object.values(top.folders)); } } return sum; }
export function run(): number { return walk({ size: 1, folders: { a: { size: 2, folders: { b: { size: 3, folders: {} } } } } }); }
