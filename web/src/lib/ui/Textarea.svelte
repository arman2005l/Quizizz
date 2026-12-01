<script>
  /** @type {{label:string,children?:import('svelte').Snippet,value?:any}&import('svelte/elements').HTMLTextareaAttributes} */
  let {label,children,value=$bindable(),...rest}=$props();
</script>
<label class="ui-field">{label}<textarea {...rest} bind:value></textarea></label>
