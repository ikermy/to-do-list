<script lang="ts">
  import { onMount } from 'svelte'

  interface Props {
    botUsername: string
    authUrl: string
  }

  let { botUsername: rawBotUsername, authUrl }: Props = $props()

  const botUsername = $derived(rawBotUsername.trim().replace(/^@+/, ''))

  let container = $state<HTMLDivElement | undefined>(undefined)

  onMount(() => {
    if (!container || !botUsername) {
      return
    }

    const script = document.createElement('script')
    script.src = 'https://telegram.org/js/telegram-widget.js?22'
    script.async = true
    script.setAttribute('data-telegram-login', botUsername)
    script.setAttribute('data-size', 'large')
    script.setAttribute('data-radius', '10')
    script.setAttribute('data-auth-url', authUrl)
    container.appendChild(script)

    return () => {
      container?.replaceChildren()
    }
  })
</script>

{#if botUsername}
  <div class="flex justify-center" bind:this={container}></div>
{:else}
  <p class="text-center text-sm text-rose-600 dark:text-rose-300">
    Не задан username бота (TELEGRAM_BOT_USERNAME).
  </p>
{/if}
