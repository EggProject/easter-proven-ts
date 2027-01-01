export function sizes(files: FileList): string[] {
  const all: string[] = [];
  for (let index = 0; index < files.length; index += 1) {
    all.push(files.item(index)?.name ?? "");
  }
  return all;
}
