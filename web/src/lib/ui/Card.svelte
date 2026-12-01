<script>
  /** @type {{children?:import('svelte').Snippet}&import('svelte/elements').HTMLAttributes<HTMLDivElement>} */
  let {children,...rest}=$props();
</script>
<div {...rest} class={['ui-card',rest.class]}>{@render children?.()}</div>
