<script>
  import {api,errorCode} from './api.js';
  import {language,messages} from './preferences.js';
  import ErrorMessage from './ErrorMessage.svelte';
  /** @type {{code?: string, initial?: string, onDone: () => void}} */
  let {code = '', initial = 'login', onDone} = $props();
  let copy = $derived(messages[$language]);
  let mode = $state('login');
  $effect(() => { mode = initial; });
  let email = $state('');
  let password = $state('');
  let busy = $state(false);
  let error = $state('');
  /** @param {SubmitEvent} event */
  async function submit(event) {
    event.preventDefault();
    error = ''; busy = true;
    try {
      await api('/student/auth/' + mode,'POST',{email,password,...(code ? {link_code:code} : {})});
      password = '';
      onDone();
    } catch (failure) {error = errorCode(failure);}
    finally {busy = false;}
  }
</script>
<form onsubmit={submit}>
  <ErrorMessage code={error}/>
  <label>{copy.email}<input type="email" bind:value={email} required maxlength="254" autocomplete="email" dir="ltr"/></label>
  <label>{copy.password}<input type="password" bind:value={password} required minlength="12" maxlength="1024" autocomplete={mode === 'register' ? 'new-password' : 'current-password'} dir="ltr"/></label>
  {#if mode === 'register'}<p class="hint">{copy.passwordHelp}</p>{/if}
  <div class="row">
    <button class="primary" disabled={busy}>{mode === 'register' ? copy.register : copy.login}</button>
    <button type="button" disabled={busy} onclick={() => {mode = mode === 'register' ? 'login' : 'register'; password = ''; error = '';}}>{mode === 'register' ? copy.login : copy.register}</button>
  </div>
</form>
<style>form{display:grid;gap:var(--space-3)}form input{inline-size:100%;box-sizing:border-box}</style>
