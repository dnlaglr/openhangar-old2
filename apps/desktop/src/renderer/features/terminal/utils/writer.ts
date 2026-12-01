const encoder = new TextEncoder();

// writer sends input in order, batching what is typed while a write is in flight, since each write is its own call.
export function writer(send: (data: Uint8Array<ArrayBuffer>) => Promise<unknown>) {
  let pending: Uint8Array<ArrayBuffer>[] = [];
  let writing = false;

  return async (data: string, binary = false) => {
    pending.push(binary ? Uint8Array.from(data, (c) => c.charCodeAt(0)) : encoder.encode(data));
    if (writing) return;
    writing = true;
    while (pending.length > 0) {
      const chunks = pending;
      pending = [];
      await send(new Uint8Array(await new Blob(chunks).arrayBuffer())).catch(() => {});
    }
    writing = false;
  };
}
