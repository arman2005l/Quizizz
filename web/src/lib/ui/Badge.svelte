<script>
  /** @type {{children?:import('svelte').Snippet,tone?:string}} */
  let {children,tone=''}=$props();
</script>
<span class={['ui-badge',tone]}>{@render children?.()}</span>
