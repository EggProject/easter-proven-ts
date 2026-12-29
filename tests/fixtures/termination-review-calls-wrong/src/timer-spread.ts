export function poll(): void { const all: [() => void] = [again]; queueMicrotask(...all); }
function again(): void { loop(); }
function loop(): void { loop(); }
