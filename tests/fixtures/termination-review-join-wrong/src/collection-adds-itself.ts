class Names extends Set<string> { public override add(name: string): this { new Names([name]); return super.add(name); } }
class Runner extends Set<() => void> { public override add(run: () => void): this { run(); return super.add(run); } }
class Pairs extends Map<string, () => void> { public override set(name: string, run: () => void): this { run(); return super.set(name, run); } }
function again(): void { new Runner([again]); }
function more(): void { new Pairs([["a", more]]); }
class Behind extends Set<() => void> { public constructor(...given: [(() => void)[]]) { super(...given); } public override add(run: () => void): this { run(); return this; } }
function third(): void { new Behind([third]); }
export function run(): void { new Names(["a"]); again(); more(); third(); }
