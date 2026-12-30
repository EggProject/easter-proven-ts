function addApplyAddsToArgumentWrong(m: number, to: number[]): void { to.push(m); }
export function sumApplyAddsToArgumentWrong(list: number[]): void { for (const x of list) { addApplyAddsToArgumentWrong.apply(undefined, [x, list]); } }

function addApplyWithTheListWrong(to: number[][], m: number[]): void { to.push(m); }
export function sumApplyWithTheListWrong(list: number[][]): void { const given: [number[][], number[]] = [list, [1]]; for (const x of list) { x.pop(); addApplyWithTheListWrong.apply(undefined, given); } }

function addBoundAddsToArgumentWrong(to: number[], m: number): void { to.push(m); }
export function sumBoundAddsToArgumentWrong(list: number[]): void { for (const x of list) { addBoundAddsToArgumentWrong.bind(undefined, list)(x); } }

function addBoundInAConstantWrong(to: number[], m: number): void { to.push(m); }
export function sumBoundInAConstantWrong(list: number[]): void { const put = addBoundInAConstantWrong.bind(undefined, list); for (const x of list) { put.call(undefined, x); } }

function addCallAddsToArgumentWrong(to: number[], m: number): void { to.push(m); }
export function sumCallAddsToArgumentWrong(list: number[]): void { for (const x of list) { addCallAddsToArgumentWrong.call(undefined, list, x); } }

function addCallAddsToThisByArrowWrong(this: number[], m: number): void { const more = (): void => { this[this.length] = m; }; more(); }
export function sumCallAddsToThisByArrowWrong(list: number[]): void { for (const x of list) { addCallAddsToThisByArrowWrong.call(list, x); } }

function addCallAddsToThisWrong(this: number[], m: number): void { this.push(m); }
export function sumCallAddsToThisWrong(list: number[]): void { for (const x of list) { addCallAddsToThisWrong.call(list, x); } }

function addReflectAddsToArgumentWrong(m: number, to: number[]): void { to.push(m); }
export function sumReflectAddsToArgumentWrong(list: number[]): void { for (const x of list) { Reflect.apply(addReflectAddsToArgumentWrong, undefined, [x, list]); } }

function addReflectAddsToThisWrong(this: number[], m: number): void { this.push(m); }
export function sumReflectAddsToThisWrong(list: number[]): void { for (const x of list) { Reflect.apply(addReflectAddsToThisWrong, list, [x]); } }

function addWhileBoundThisWrong(this: number[], m: number): void { this.push(m); }
export function sumWhileBoundThisWrong(list: number[]): void { let i = 0; while (i < list.length) { addWhileBoundThisWrong.bind(list)(i); i += 1; } }

function addWhileBoundWrong(to: number[], m: number): void { to.push(m); }
export function sumWhileBoundWrong(list: number[]): void { let i = 0; while (i < list.length) { addWhileBoundWrong.bind(undefined, list)(i); i += 1; } }

function addWhileCallWrong(to: number[], m: number): void { to.push(m); }
export function sumWhileCallWrong(list: number[]): void { let i = 0; while (i < list.length) { addWhileCallWrong.call(undefined, list, i); i += 1; } }

function addWhileReflectThisWrong(this: number[], m: number): void { this.push(m); }
export function sumWhileReflectThisWrong(list: number[]): void { let i = 0; while (i < list.length) { Reflect.apply(addWhileReflectThisWrong, list, [i]); i += 1; } }

function addWhileThisWrong(this: number[], m: number): void { this.push(m); }
export function sumWhileThisWrong(list: number[]): void { let i = 0; while (i < list.length) { addWhileThisWrong.call(list, i); i += 1; } }
