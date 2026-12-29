type Nested = Nested[];
export function run(): number { const list: Nested = []; list.push(list); return list.flat(Infinity as 3).length; }
