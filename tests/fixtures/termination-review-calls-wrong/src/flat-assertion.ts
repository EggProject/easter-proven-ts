export function run(): number { const list: any[] = []; list.push(list); return (list as number[][]).flat(Infinity).length; }
