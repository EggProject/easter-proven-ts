export async function read(files: FileList): Promise<string[]> {
  return Promise.all([...files].map(async (file: File): Promise<string> => file.text()));
}
