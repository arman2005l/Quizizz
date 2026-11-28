<script>
  import {language, messages} from './preferences.js';
  /** @type {{code: string}} */
  let {code} = $props();
  let errors = $derived(messages[$language].errors);
</script>

{#if code}
  <p class="notice error" role="alert">
    {Object.hasOwn(errors, code) ? errors[/** @type {keyof typeof errors} */ (code)] : errors.internal_error}
  </p>
{/if}
