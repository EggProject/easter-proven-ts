export class Outline {
  private readonly lines: string[] = [];
  add(node: Element, level: number): void {
    this.lines.push(" ".repeat(Math.max(0, Math.min(level, 20))) + node.tagName);
    for (let index = 0; index < node.children.length; index++) {
      const child = node.children[index];
      if (child !== undefined) {
        this.add(child, level + 1);
      }
    }
  }
}
