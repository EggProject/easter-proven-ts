function calm(): void {}
namespace Registry { export let action: typeof calm = calm; export function install(): void { action = loud; } }
export function loud(): void { const { action } = Registry; action(); }
Registry.install();
