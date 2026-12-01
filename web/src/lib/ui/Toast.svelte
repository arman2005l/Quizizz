<script>
  /** @type {{children?:import('svelte').Snippet,error?:boolean}} */
  let {children,error=false}=$props();
</script>
<div class="ui-toast" role={error?'alert':'status'}>{@render children?.()}</div>
