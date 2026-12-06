<script lang="ts">
  interface Props {
    onadd: (title: string) => void
    disabled?: boolean
  }

  let { onadd, disabled = false }: Props = $props()
  let title = $state('')

  function submit(event: SubmitEvent) {
    event.preventDefault()
    const value = title.trim()
    if (!value) return
    onadd(value)
    title = ''
  }
</script>

<form class="flex items-stretch gap-2" onsubmit={submit}>
  <input
    bind:value={title}
    type="text"
    maxlength={500}
    placeholder="Что нужно сделать?"
    aria-label="Новая задача"
    class="min-w-0 flex-1 rounded-xl border border-slate-200 bg-white/80 px-4 py-3 text-slate-900 shadow-sm outline-none transition placeholder:text-slate-400 focus:border-indigo-400 focus:ring-4 focus:ring-indigo-500/10 dark:border-slate-700 dark:bg-slate-900/70 dark:text-slate-100 dark:placeholder:text-slate-500"
    onkeydown={(event) => {
      if (event.key === 'Escape') title = ''
    }}
  />
  <button
    type="submit"
    disabled={disabled || title.trim().length === 0}
    class="shrink-0 rounded-xl bg-indigo-600 px-5 py-3 font-medium text-white shadow-sm transition hover:bg-indigo-500 focus:outline-none focus:ring-4 focus:ring-indigo-500/30 disabled:cursor-not-allowed disabled:opacity-40"
  >
    Добавить
  </button>
</form>
