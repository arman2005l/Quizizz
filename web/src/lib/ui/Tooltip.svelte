<script>
  /** @type {{text:string,children?:import('svelte').Snippet}} */
  let {text,children}=$props();
</script>
<span class="ui-tooltip">{@render children?.()}<span role="tooltip">{text}</span></span>
