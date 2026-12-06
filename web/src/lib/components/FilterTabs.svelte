<script lang="ts">
  import type { Filter, Counts } from '../types'

  interface Props {
    value: Filter
    counts: Counts
    onchange: (filter: Filter) => void
  }

  let { value, counts, onchange }: Props = $props()

  const tabs: { key: Filter; label: string }[] = [
    { key: 'all', label: 'Все' },
    { key: 'active', label: 'Активные' },
    { key: 'done', label: 'Выполненные' },
  ]
</script>

<div class="flex flex-wrap gap-1 rounded-xl bg-slate-100 p-1 dark:bg-slate-800/60">
  {#each tabs as tab (tab.key)}
    <button
      type="button"
      onclick={() => onchange(tab.key)}
      aria-pressed={value === tab.key}
      class="flex-1 rounded-lg px-3 py-2 text-sm font-medium transition {value === tab.key
        ? 'bg-white text-slate-900 shadow-sm dark:bg-slate-700 dark:text-white'
        : 'text-slate-500 hover:text-slate-800 dark:text-slate-400 dark:hover:text-slate-200'}"
    >
      {tab.label}
      <span class="ml-1 text-xs opacity-70">{counts[tab.key]}</span>
    </button>
  {/each}
</div>
