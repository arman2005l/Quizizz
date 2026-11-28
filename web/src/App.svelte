<script>
  import { onMount, tick } from 'svelte';
  import { language, messages, theme } from './preferences.js';

  let copy = $derived(messages[$language]);
  let owner = $state('anonymous');
  let action = $state('');
  let pending = $state(true);
  let error = $state('');
  let email = $state('');
  let password = $state('');
  /** @type {HTMLInputElement | undefined} */
  let emailInput = $state();

  /** @param {string} path @param {string} method @param {{email: string, password: string}} [data] */
  async function request(path, method, data) {
    let response;
    try {
      response = await fetch(path, {
        method,
        ...(data && { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(data) }),
      });
    } catch {
      throw new Error('network_error');
    }
    if (response.status === 204) return;
    const result = await response.json().catch(() => null);
    if (!response.ok) throw new Error(result?.error ?? 'internal_error');
    if (!['anonymous', 'teacher', 'instant'].includes(result?.kind)) throw new Error('internal_error');
    owner = result.kind;
  }

  /** @param {() => Promise<void>} work */
  async function run(work) {
    error = '';
    pending = true;
    try { await work(); }
    catch (failure) { error = failure instanceof Error ? failure.message : 'internal_error'; }
    finally { pending = false; }
  }

  onMount(() => { void run(() => request('/api/owner', 'GET')); });

  /** @param {string} value */
  async function openAccount(value) {
    action = value;
    error = '';
    password = '';
    await tick();
    emailInput?.focus();
  }

  /** @param {SubmitEvent} event */
  function submit(event) {
    event.preventDefault();
    void run(async () => {
      await request('/api/auth/' + action, 'POST', { email, password });
      action = '';
      password = '';
    });
  }
</script>

<header>
  <a class="brand" href="/">{copy.brand}</a>
  <div class="preferences">
    <label>
      <span>{copy.language}</span>
      <select value={$language} onchange={(event) => language.set(event.currentTarget.value)}>
        <option value="en" lang="en" dir="ltr">{messages.en.languageName}</option>
        <option value="fa" lang="fa" dir="rtl">{messages.fa.languageName}</option>
      </select>
    </label>
    <label>
      <span>{copy.theme}</span>
      <select value={$theme} onchange={(event) => theme.set(event.currentTarget.value)}>
        <option value="system">{copy.systemTheme}</option>
        <option value="light">{copy.lightTheme}</option>
        <option value="dark">{copy.darkTheme}</option>
      </select>
    </label>
  </div>
</header>

<main>
  <section aria-labelledby="landing-title">
    <p class="eyebrow">{copy.eyebrow}</p>
    <h1 id="landing-title">{copy.heading}</h1>
    <p class="intro">{copy.intro}</p>

    {#if owner === 'teacher'}
      <p class="success" role="status">{copy.teacherReady}</p>
      <button disabled={pending} onclick={() => run(async () => {
        await request('/api/auth/logout', 'POST');
        owner = 'anonymous';
        await request('/api/owner', 'GET');
      })}>{copy.logout}</button>
    {:else}
      {#if owner === 'instant'}
        <p class="success" role="status">{copy.instantReady}</p>
      {/if}
      {#if action}
        <form onsubmit={submit}>
          <label>{copy.email}
            <input bind:this={emailInput} bind:value={email} type="email" dir="ltr" autocomplete="email" required maxlength="254" />
          </label>
          <label>{copy.password}
            <input bind:value={password} type="password" dir="ltr" required maxlength="1024"
              autocomplete={action === 'register' ? 'new-password' : 'current-password'}
              aria-describedby={action === 'register' ? 'password-help' : undefined} />
          </label>
          {#if action === 'register'}<p id="password-help" class="hint">{copy.passwordHelp}</p>{/if}
          <div class="actions">
            <button class="primary" type="submit" disabled={pending}>{action === 'register' ? copy.register : copy.login}</button>
            <button type="button" disabled={pending} onclick={() => openAccount(action === 'register' ? 'login' : 'register')}>
              {action === 'register' ? copy.login : copy.register}
            </button>
            <button type="button" disabled={pending} onclick={() => { action = ''; password = ''; error = ''; }}>{copy.back}</button>
          </div>
        </form>
      {:else}
        <div class="actions">
          {#if owner === 'anonymous'}
            <button class="primary" disabled={pending} onclick={() => run(() => request('/api/auth/instant', 'POST'))}>{copy.instant}</button>
          {:else}
            <button disabled={pending} onclick={() => run(async () => {
              await request('/api/auth/instant/exit', 'POST');
              owner = 'anonymous';
            })}>{copy.exit}</button>
          {/if}
          <button disabled={pending} onclick={() => openAccount('login')}>{copy.account}</button>
        </div>
      {/if}
    {/if}
    {#if pending}<p class="hint" role="status">{copy.waiting}</p>{/if}
    {#if error}<p class="error" role="alert">{Object.hasOwn(copy.errors, error) ? copy.errors[/** @type {keyof typeof copy.errors} */ (error)] : copy.errors.internal_error}</p>{/if}
  </section>
</main>

<style>
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    max-inline-size: 72rem;
    margin-inline: auto;
    padding: var(--space-4);
  }
  .brand { color: var(--primary); font-weight: 750; text-decoration: none; }
  .preferences, .actions { display: flex; flex-wrap: wrap; align-items: end; gap: var(--space-2); }
  .preferences label { font-size: .875rem; }
  main { padding: clamp(1rem, 5vw, 4rem) var(--space-4); }
  section {
    max-inline-size: 44rem;
    margin-inline: auto;
    padding: clamp(1.25rem, 5vw, 4rem);
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--surface);
    box-shadow: var(--shadow);
  }
  h1 { margin-block: var(--space-3); font-size: clamp(2rem, 6vw, 3.75rem); line-height: 1.2; }
  .eyebrow { color: var(--primary); font-size: .875rem; font-weight: 750; margin: 0; }
  .intro { color: var(--muted); margin-block: 0 var(--space-5); }
  label, form { display: grid; gap: var(--space-1); }
  form { gap: var(--space-3); }
  .hint { color: var(--muted); margin-block: var(--space-1); font-size: .875rem; }
  .success, .error { padding: var(--space-2) var(--space-3); border-radius: var(--radius); }
  .success { color: var(--success); background: var(--success-soft); }
  .error { color: var(--error); background: var(--error-soft); }
</style>
