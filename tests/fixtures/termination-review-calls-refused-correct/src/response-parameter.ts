export async function body(response: Response): Promise<unknown> { const read: unknown = await response.json(); return read; }
