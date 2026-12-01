<script>
  /** @type {{label:string,checked?:boolean,disabled?:boolean}} */
  let {label,checked=$bindable(false),disabled=false}=$props();
</script>
<label class="switch"><input type="checkbox" role="switch" bind:checked {disabled}/>{label}</label>
<style>.switch{display:flex;align-items:center;gap:var(--space-2)}input{appearance:none;inline-size:2.75rem;min-block-size:1.5rem;border-radius:var(--radius-pill);padding:2px;background:var(--surface-muted);cursor:pointer}input::before{content:'';display:block;inline-size:1rem;block-size:1rem;border-radius:50%;background:var(--muted);transition:transform var(--ease)}input:checked{background:var(--primary)}input:checked::before{background:var(--on-primary);transform:translateX(1.2rem)}input:dir(rtl):checked::before{transform:translateX(-1.2rem)}</style>
