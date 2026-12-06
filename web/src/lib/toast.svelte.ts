export type ToastKind = 'error' | 'success'

export interface Toast {
  id: number
  message: string
  kind: ToastKind
}

let seq = 0

export const toasts = $state<Toast[]>([])

export function pushToast(message: string, kind: ToastKind = 'error'): void {
  const id = ++seq
  toasts.push({ id, message, kind })
  setTimeout(() => dismissToast(id), 4500)
}

export function dismissToast(id: number): void {
  const index = toasts.findIndex((toast) => toast.id === id)
  if (index !== -1) {
    toasts.splice(index, 1)
  }
}
