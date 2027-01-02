// The file dialogs of the web build (ADR 0061): Davish runs in a container,
// so the page asks for the files and sends them over, and what Davish saves
// comes back as a browser download. The other half is internal/webui/files.go.

export const PICK_EVENT = 'web:pick'
export const FILE_EVENT = 'web:file'

export interface PickAsk {
  id: string
  accept?: string[]
  many?: boolean
  folder?: boolean
}

type Request = (url: string, init?: RequestInit) => Promise<Response>

/** Sends files to an open pick and ends it; returns the copies' paths. */
async function send(request: Request, id: string, files: Iterable<File>): Promise<string[]> {
  for (const f of files) {
    const path = encodeURIComponent(f.webkitRelativePath || f.name)
    const res = await request(`/api/pick/${id}?path=${path}`, { method: 'PUT', body: f }).catch(
      // Gone or unreadable since it was chosen; the call that asked must not wait on it.
      () => request(`/api/pick/${id}?failed`, { method: 'POST' }),
    )
    // The server ended the pick, and that call says why.
    if (res.status !== 204) return []
  }
  const res = await request(`/api/pick/${id}`, { method: 'POST' })
  return res.ok ? (((await res.json()) as string[] | null) ?? []) : []
}

/** Opens the browser's file chooser for a call that waits on it. */
export function pick(request: Request, ask: PickAsk): void {
  // Every tab hears the event; the chooser opens only where the person just
  // clicked, as browsers allow it nowhere else.
  if (navigator.userActivation && !navigator.userActivation.isActive) return
  const input = document.createElement('input')
  input.type = 'file'
  input.multiple = ask.many ?? false
  input.accept = (ask.accept ?? []).join(',')
  input.webkitdirectory = ask.folder ?? false
  input.onchange = () => void send(request, ask.id, input.files ?? []).catch(() => {})
  input.oncancel = () => void send(request, ask.id, []).catch(() => {})
  input.click()
}

/** Downloads a file that waits, unless another tab was first. */
export async function collect(request: Request, id: string): Promise<void> {
  const res = await request(`/api/file/${id}`, { method: 'POST' })
  if (!res.ok) return
  const a = document.createElement('a')
  a.href = `/download/${await res.text()}`
  a.download = ''
  a.click()
}

type Dropped = (x: number, y: number, paths: string[]) => void

/**
 * Files dropped from the computer. Without this the browser would leave
 * Davish to show the file. Returns what stops it.
 */
export function onFileDrop(request: Request, callback: Dropped): () => void {
  // Drags inside Davish carry no files and are left alone.
  const fromOutside = (e: DragEvent) => e.dataTransfer?.types.includes('Files') ?? false
  const over = (e: DragEvent) => {
    if (fromOutside(e)) e.preventDefault()
  }
  const drop = (e: DragEvent) => {
    if (!fromOutside(e)) return
    e.preventDefault()
    // A folder comes as an entry with no content; the folder button sends those.
    const files = [...(e.dataTransfer?.items ?? [])]
      .filter((i) => i.webkitGetAsEntry()?.isFile)
      .map((i) => i.getAsFile())
      .filter((f) => f !== null)
    if (files.length === 0) return
    void (async () => {
      const res = await request('/api/pick', { method: 'POST' })
      if (!res.ok) return
      const paths = await send(request, await res.text(), files)
      if (paths.length > 0) callback(e.clientX, e.clientY, paths)
    })()
  }
  window.addEventListener('dragover', over)
  window.addEventListener('drop', drop)
  return () => {
    window.removeEventListener('dragover', over)
    window.removeEventListener('drop', drop)
  }
}
