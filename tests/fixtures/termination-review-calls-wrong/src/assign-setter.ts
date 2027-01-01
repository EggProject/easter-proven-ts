function other(): void { void 0; }
const target: { run: () => void } = { set run(given: () => void) { given(); }, get run(): () => void { return other; } };
export function loop(): void { Object.assign(target, { run: loop }); }
