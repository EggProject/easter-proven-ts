class Base { public label(): string { return "a"; } }
class Child extends Base { public override label(): string { const made: { text: string } = { text: super.label() }; return made.text; } }
export function show(): string { return new Child().label(); }
