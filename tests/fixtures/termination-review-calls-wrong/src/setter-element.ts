export class Box { other: Box; constructor(other: Box) { this.other = other; } set value(next: number) { store(this.other, next); } }
function store(box: Box, next: number): void { box["value"] = next; }
