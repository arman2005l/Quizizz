<script>
  /** @type {{label:string,value:string,options:{value:string,label:string,text:string}[],onchange:(value:string)=>void}} */
  let {label,value,options,onchange} = $props();
  /** @param {KeyboardEvent} event @param {number} index */
  function keys(event,index) {
    const rtl = getComputedStyle(/** @type {HTMLElement} */ (event.currentTarget)).direction === 'rtl';
    const delta = event.key === 'ArrowRight' ? (rtl ? -1 : 1) : event.key === 'ArrowLeft' ? (rtl ? 1 : -1) : event.key === 'ArrowDown' ? 1 : event.key === 'ArrowUp' ? -1 : 0;
    if (!delta && !['Home','End'].includes(event.key)) return;
    event.preventDefault();
    const next = event.key === 'Home' ? 0 : event.key === 'End' ? options.length-1 : (index+delta+options.length)%options.length;
    onchange(options[next].value);
    /** @type {HTMLElement} */ (event.currentTarget).parentElement?.querySelectorAll('button')[next]?.focus();
  }
</script>
<div class="segments" role="radiogroup" aria-label={label} style:--count={options.length} style:--index={Math.max(0,options.findIndex(option=>option.value===value))}>
  {#each options as option,index}
    <button type="button" role="radio" aria-checked={value===option.value} aria-label={option.label} title={option.label} tabindex={value===option.value?0:-1} onclick={()=>onchange(option.value)} onkeydown={event=>keys(event,index)}>{option.text}</button>
  {/each}
</div>
<style>
  .segments { display:grid; grid-template-columns:repeat(var(--count),1fr); position:relative; isolation:isolate; padding:3px; border:1px solid var(--border); background:var(--surface-muted); border-radius:var(--radius-pill); }
  .segments::before { content:''; position:absolute; z-index:-1; inset-block:3px; inset-inline-start:calc(3px + (100% - 6px) / var(--count) * var(--index)); inline-size:calc((100% - 6px) / var(--count)); border-radius:var(--radius-pill); background:var(--surface); box-shadow:var(--shadow-sm); transition:inset-inline-start var(--duration-normal) var(--easing); }
  button { background:transparent; border:0; border-radius:var(--radius-pill); min-block-size:2.25rem; min-inline-size:2.25rem; padding:0 .5rem; color:var(--muted); }
  button[aria-checked=true] { color:var(--primary); }
  button:hover:not(:disabled) { background:transparent; color:var(--primary); }
  @media(max-width:360px) { button { padding:0 .25rem; min-inline-size:1.9rem; } }
</style>
