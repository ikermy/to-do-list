<script lang="ts">
  import { onMount } from 'svelte'
  import type { Task } from '../api/client'
  import TaskItem from './TaskItem.svelte'

  interface Props {
    tasks: Task[]
    busyIds: Set<string>
    loading?: boolean
    notificationsAvailable?: boolean
    ontoggle: (task: Task) => void
    ondelete: (task: Task) => void
    onupdateschedule: (task: Task, dueAt: string | null, notifyTelegram: boolean) => void
  }

  let {
    tasks,
    busyIds,
    loading = false,
    notificationsAvailable = false,
    ontoggle,
    ondelete,
    onupdateschedule,
  }: Props = $props()

  // A shared reactive clock keeps overdue badges fresh without a reload.
  let now = $state(Date.now())

  onMount(() => {
    function tick() {
      now = Date.now()
    }
    const id = setInterval(tick, 15_000)
    const onVisible = () => {
      if (document.visibilityState === 'visible') tick()
    }
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      clearInterval(id)
      document.removeEventListener('visibilitychange', onVisible)
    }
  })
</script>

{#if loading && tasks.length === 0}
  <ul class="space-y-2" aria-busy="true">
    {#each [0, 1, 2] as row (row)}
      <li class="h-[54px] animate-pulse rounded-xl bg-slate-200/70 dark:bg-slate-800/60"></li>
    {/each}
  </ul>
{:else if tasks.length === 0}
  <div
    class="flex flex-col items-center justify-center rounded-xl border border-dashed border-slate-300 px-6 py-12 text-center dark:border-slate-700"
  >
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
      class="mb-3 h-10 w-10 text-slate-300 dark:text-slate-600"
      aria-hidden="true"
    >
      <path d="M9 11l3 3L22 4" />
      <path d="M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11" />
    </svg>
    <p class="text-sm text-slate-500 dark:text-slate-400">Задач пока нет</p>
    <p class="mt-1 text-xs text-slate-400 dark:text-slate-600">Добавьте первую задачу выше</p>
  </div>
{:else}
  <ul class="space-y-2">
    {#each tasks as task (task.id)}
      <TaskItem
        {task}
        {now}
        busy={busyIds.has(task.id)}
        {notificationsAvailable}
        {ontoggle}
        {ondelete}
        {onupdateschedule}
      />
    {/each}
  </ul>
{/if}
