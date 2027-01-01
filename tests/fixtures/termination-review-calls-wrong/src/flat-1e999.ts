export function run(): number { const list: unknown[] = []; list.push(list); return list.flat(1e999).length; }
