<script lang="ts">
  import type { Task } from '../api/client'

  interface Props {
    task: Task
    busy?: boolean
    ontoggle: (task: Task) => void
    ondelete: (task: Task) => void
  }

  let { task, busy = false, ontoggle, ondelete }: Props = $props()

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
  const overdue = $derived(!!due && !task.done && due.getTime() < Date.now())
</script>

<li
  class="group flex items-center gap-3 rounded-xl border border-slate-200/80 bg-white/80 px-4 py-3 shadow-sm transition hover:border-indigo-200 hover:shadow-md dark:border-slate-800 dark:bg-slate-900/60 dark:hover:border-indigo-500/40"
>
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
        class="mt-0.5 block text-xs {overdue
          ? 'font-medium text-rose-600 dark:text-rose-300'
          : 'text-slate-400 dark:text-slate-500'}"
      >
        {overdue ? 'Просрочено · ' : 'Срок: '}{dueLabel}
      </span>
    {/if}
  </div>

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
</li>
