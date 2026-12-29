function stop(): void { return; }
namespace Steps { export let hook: () => void = stop; export function go(): void { hook(); } }
export function run(): void { Steps.hook = run; Steps.go(); }
