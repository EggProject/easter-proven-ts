interface Shape { go(): void }
function start(list: Shape): void { list.go(); }
export namespace Steps { export function go(): void { start(Steps); } }
