<script lang="ts">
  import type { Task } from './lib/api/client'
  import {
    useCreateTask,
    useDeleteTask,
    useTasksQuery,
    useToggleTask,
  } from './lib/api/tasks.svelte'
  import FilterTabs from './lib/components/FilterTabs.svelte'
  import TaskComposer from './lib/components/TaskComposer.svelte'
  import TaskList from './lib/components/TaskList.svelte'
  import Toasts from './lib/components/Toasts.svelte'
  import type { Counts, Filter } from './lib/types'

  const tasksQuery = useTasksQuery()
  const createTask = useCreateTask()
  const toggleTask = useToggleTask()
  const deleteTask = useDeleteTask()

  let filter = $state<Filter>('all')

  const allTasks = $derived(tasksQuery.data ?? [])

  const counts = $derived<Counts>({
    all: allTasks.length,
    active: allTasks.filter((task) => !task.done).length,
    done: allTasks.filter((task) => task.done).length,
  })

  const visibleTasks = $derived(
    filter === 'active'
      ? allTasks.filter((task) => !task.done)
      : filter === 'done'
        ? allTasks.filter((task) => task.done)
        : allTasks,
  )

  const busyIds = $derived.by(() => {
    const ids = new Set<string>()
    if (toggleTask.isPending && toggleTask.variables) {
      ids.add(toggleTask.variables.id)
    }
    if (deleteTask.isPending && deleteTask.variables) {
      ids.add(deleteTask.variables.id)
    }
    return ids
  })

  function handleCreate(title: string) {
    createTask.mutate(title)
  }

  function handleToggle(task: Task) {
    toggleTask.mutate({ id: task.id, done: !task.done, version: task.version })
  }

  function handleDelete(task: Task) {
    deleteTask.mutate({ id: task.id })
  }
</script>

<main class="mx-auto flex min-h-screen w-full max-w-2xl flex-col px-4 py-10 sm:py-16">
  <header class="mb-8">
    <div class="flex items-end justify-between gap-4">
      <div>
        <h1 class="text-3xl font-bold tracking-tight text-slate-900 dark:text-white">
          Список задач
        </h1>
        <p class="mt-1 text-sm text-slate-500 dark:text-slate-400">
          {counts.active}
          активных · {counts.done}
          выполнено
        </p>
      </div>
      <span
        class="rounded-full bg-indigo-600/10 px-3 py-1 text-xs font-medium text-indigo-600 dark:bg-indigo-400/10 dark:text-indigo-300"
      >
        Go · Svelte 5
      </span>
    </div>
  </header>

  <section
    class="rounded-2xl border border-slate-200/80 bg-white/70 p-4 shadow-xl shadow-slate-200/40 backdrop-blur sm:p-6 dark:border-slate-800 dark:bg-slate-900/60 dark:shadow-black/20"
  >
    <TaskComposer onadd={handleCreate} disabled={createTask.isPending} />

    <div class="mt-4">
      <FilterTabs value={filter} {counts} onchange={(next) => (filter = next)} />
    </div>

    <div class="mt-4">
      {#if tasksQuery.isError}
        <div
          class="flex flex-col items-center gap-3 rounded-xl border border-rose-200 bg-rose-50/70 px-6 py-8 text-center dark:border-rose-900 dark:bg-rose-950/40"
        >
          <p class="text-sm text-rose-700 dark:text-rose-200">
            Не удалось загрузить задачи
          </p>
          <button
            type="button"
            class="rounded-lg bg-rose-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-rose-500"
            onclick={() => tasksQuery.refetch()}
          >
            Повторить
          </button>
        </div>
      {:else}
        <TaskList
          tasks={visibleTasks}
          {busyIds}
          loading={tasksQuery.isPending}
          ontoggle={handleToggle}
          ondelete={handleDelete}
        />
      {/if}
    </div>
  </section>

  <footer class="mt-6 text-center text-xs text-slate-400 dark:text-slate-600">
    Optimistic UI · TanStack Query · Clean Architecture
  </footer>
</main>

<Toasts />
