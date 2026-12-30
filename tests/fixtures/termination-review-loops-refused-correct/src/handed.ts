function addApplyCorrect(n: number, m: number): number { return m + n * 0; }
export function sumApplyCorrect(list: number[]): number { let n = 0; for (const x of list) { n = addApplyCorrect.apply(undefined, [n, x]); } return n; }

function addBoundCorrect(n: number, m: number): number { return m + n * 0; }
export function sumBoundCorrect(list: number[]): number { let n = 0; for (const x of list) { n = addBoundCorrect.bind(undefined, n)(x); } return n; }

function addCallCorrect(n: number, m: number): number { return m + n * 0; }
export function sumCallCorrect(list: number[]): number { let n = 0; for (const x of list) { n = addCallCorrect.call(undefined, n, x); } return n; }

function addReflectCorrect(n: number, m: number): number { return m + n * 0; }
export function sumReflectCorrect(list: number[]): number { let n = 0; for (const x of list) { n = Reflect.apply(addReflectCorrect, undefined, [n, x]); } return n; }

function addWhileCallCorrect(n: number, m: number): number { return m + n * 0; }
export function sumWhileCallCorrect(list: number[]): number { let n = 0; let iWhileCallCorrect = 0; while (iWhileCallCorrect < list.length) { n = addWhileCallCorrect.call(undefined, n, 1); n = Reflect.apply(addWhileCallCorrect, undefined, [n, 1]); n = addWhileCallCorrect.bind(undefined, n)(1); iWhileCallCorrect += 1; } return n; }
