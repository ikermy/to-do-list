<script lang="ts">
  import type { Task } from '../api/client'

  interface Props {
    task: Task
    now: number
    busy?: boolean
    notificationsAvailable?: boolean
    ontoggle: (task: Task) => void
    ondelete: (task: Task) => void
    onupdateschedule: (task: Task, dueAt: string | null, notifyTelegram: boolean) => void
  }

  let {
    task,
    now,
    busy = false,
    notificationsAvailable = false,
    ontoggle,
    ondelete,
    onupdateschedule,
  }: Props = $props()

  let editing = $state(false)
  let dueAtLocal = $state('')
  let notifyTelegram = $state(true)

  const due = $derived(task.dueAt ? new Date(task.dueAt) : undefined)
  const dueLabel = $derived(
    due && !Number.isNaN(due.getTime())
      ? new Intl.DateTimeFormat('ru-RU', {
          day: '2-digit',
          month: '2-digit',
          hour: '2-digit',
          minute: '2-digit',
        }).format(due)
      : '',
  )
  const overdue = $derived(!!due && !task.done && due.getTime() <= now)
  const showNotifyBadge = $derived(
    !!task.dueAt && task.notifyTelegram && notificationsAvailable,
  )

  function toLocalInput(value: string | null | undefined): string {
    if (!value) return ''
    const date = new Date(value)
    if (Number.isNaN(date.getTime())) return ''
    const offset = date.getTimezoneOffset() * 60_000
    return new Date(date.getTime() - offset).toISOString().slice(0, 16)
  }

  function startEdit() {
    dueAtLocal = toLocalInput(task.dueAt)
    notifyTelegram = task.notifyTelegram
    editing = true
  }

  function cancelEdit() {
    editing = false
  }

  function saveSchedule() {
    let dueAt: string | null = null
    if (dueAtLocal) {
      const parsed = new Date(dueAtLocal)
      if (!Number.isNaN(parsed.getTime())) {
        dueAt = parsed.toISOString()
      }
    }
    const notify = !!dueAt && notificationsAvailable && notifyTelegram
    onupdateschedule(task, dueAt, notify)
    editing = false
  }
</script>

<li
  class="group rounded-xl border border-slate-200/80 bg-white/80 px-4 py-3 shadow-sm transition hover:border-indigo-200 hover:shadow-md dark:border-slate-800 dark:bg-slate-900/60 dark:hover:border-indigo-500/40"
>
  <div class="flex items-center gap-3">
    <input
      type="checkbox"
      class="h-5 w-5 shrink-0 cursor-pointer rounded accent-indigo-600 disabled:cursor-wait"
      checked={task.done}
      disabled={busy}
      aria-label={task.done ? 'Отметить как активную' : 'Отметить выполненной'}
      onchange={() => ontoggle(task)}
    />

    <div class="min-w-0 flex-1">
      <span
        class="block truncate text-[15px] transition-colors {task.done
          ? 'text-slate-400 line-through dark:text-slate-500'
          : 'text-slate-800 dark:text-slate-100'}"
        title={task.title}
      >
        {task.title}
      </span>
      {#if dueLabel}
        <span
          class="mt-0.5 flex items-center gap-1 text-xs {overdue
            ? 'font-medium text-rose-600 dark:text-rose-300'
            : 'text-slate-400 dark:text-slate-500'}"
        >
          {#if showNotifyBadge}
            <svg
              xmlns="http://www.w3.org/2000/svg"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
              class="h-3 w-3 shrink-0"
              aria-hidden="true"
            >
              <path d="M22 2 11 13" />
              <path d="M22 2 15 22l-4-9-9-4 20-7Z" />
            </svg>
          {/if}
          {overdue ? 'Просрочено · ' : 'Срок: '}{dueLabel}
        </span>
      {/if}
    </div>

    <button
      type="button"
      class="shrink-0 rounded-lg p-2 text-slate-400 opacity-70 transition hover:bg-indigo-50 hover:text-indigo-600 focus:opacity-100 focus:outline-none focus:ring-2 focus:ring-indigo-400 disabled:cursor-wait dark:hover:bg-indigo-950/40 sm:opacity-0 sm:group-hover:opacity-100"
      disabled={busy}
      aria-label="Изменить срок"
      onclick={startEdit}
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        class="h-4 w-4"
        aria-hidden="true"
      >
        <path d="M12 20h9" />
        <path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z" />
      </svg>
    </button>

    <button
      type="button"
      class="shrink-0 rounded-lg p-2 text-slate-400 opacity-70 transition hover:bg-rose-50 hover:text-rose-600 focus:opacity-100 focus:outline-none focus:ring-2 focus:ring-rose-400 disabled:cursor-wait dark:hover:bg-rose-950/40 sm:opacity-0 sm:group-hover:opacity-100"
      disabled={busy}
      aria-label="Удалить задачу"
      onclick={() => ondelete(task)}
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        stroke-width="2"
        stroke-linecap="round"
        stroke-linejoin="round"
        class="h-4 w-4"
        aria-hidden="true"
      >
        <path d="M3 6h18" />
        <path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
        <path d="M19 6l-1 14a2 2 0 0 1-2 2H8a2 2 0 0 1-2-2L5 6" />
        <path d="M10 11v6M14 11v6" />
      </svg>
    </button>
  </div>

  {#if editing}
    <div class="mt-3 border-t border-slate-200/70 pt-3 dark:border-slate-800">
      <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
        <input
          bind:value={dueAtLocal}
          type="datetime-local"
          aria-label="Срок выполнения"
          class="min-w-0 rounded-lg border border-slate-200 bg-white/80 px-3 py-2 text-sm text-slate-700 shadow-sm outline-none transition focus:border-indigo-400 focus:ring-4 focus:ring-indigo-500/10 sm:w-48 dark:border-slate-700 dark:bg-slate-900/70 dark:text-slate-200 [color-scheme:light] dark:[color-scheme:dark]"
        />
        {#if notificationsAvailable}
          <label
            class="inline-flex w-fit cursor-pointer select-none items-center gap-1.5 text-xs text-slate-500 transition dark:text-slate-400 {dueAtLocal
              ? ''
              : 'opacity-50'}"
            title={dueAtLocal ? 'Напомнить в Telegram' : 'Сначала укажите срок'}
          >
            <input
              type="checkbox"
              bind:checked={notifyTelegram}
              disabled={!dueAtLocal}
              class="h-4 w-4 rounded accent-indigo-600"
            />
            <svg
              xmlns="http://www.w3.org/2000/svg"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2"
              stroke-linecap="round"
              stroke-linejoin="round"
              class="h-3.5 w-3.5"
              aria-hidden="true"
            >
              <path d="M22 2 11 13" />
              <path d="M22 2 15 22l-4-9-9-4 20-7Z" />
            </svg>
            <span>Telegram</span>
          </label>
        {/if}
        <div class="flex gap-2 sm:ml-auto">
          <button
            type="button"
            class="rounded-lg bg-indigo-600 px-3 py-1.5 text-xs font-medium text-white transition hover:bg-indigo-500 disabled:cursor-wait disabled:opacity-50"
            disabled={busy}
            onclick={saveSchedule}
          >
            Сохранить
          </button>
          <button
            type="button"
            class="rounded-lg border border-slate-200 px-3 py-1.5 text-xs font-medium text-slate-600 transition hover:bg-slate-50 disabled:opacity-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
            disabled={busy}
            onclick={cancelEdit}
          >
            Отмена
          </button>
        </div>
      </div>
      <p class="mt-1.5 text-[11px] text-slate-400 dark:text-slate-500">
        Очистите поле, чтобы убрать срок.
      </p>
    </div>
  {/if}
</li>
