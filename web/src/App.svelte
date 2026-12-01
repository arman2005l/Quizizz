<script>
  import { onMount, tick } from 'svelte';
  import { language, messages, theme, effectiveTheme } from './preferences.js';
  import SegmentedControl from './lib/ui/SegmentedControl.svelte';
  import Button from './lib/ui/Button.svelte';
  import Card from './lib/ui/Card.svelte';
  import Skeleton from './lib/ui/Skeleton.svelte';
  import EmptyState from './lib/ui/EmptyState.svelte';
  import LandingDetails from './LandingDetails.svelte';
  import developer from './config/developer.js';
  import { api } from './api.js';
  import Dashboard from './Dashboard.svelte';
  import Editor from './Editor.svelte';
  import Join from './Join.svelte';
  import Projector from './Projector.svelte';
  import TeacherExam from './TeacherExam.svelte';
  import StudentAccount from './StudentAccount.svelte';
  import ClassAnalytics from './ClassAnalytics.svelte';

  const joinRoute = location.pathname.match(/^\/j\/([^/]+)$/);
  const homeRoute = location.pathname === '/';
  const developerRoute = /^\/developer\/?$/.test(location.pathname);
  const studentRoute = /^\/student(?:\/results)?\/?$/.test(location.pathname);
  const classRoute = location.pathname.match(/^\/classes\/(\d+)\/?$/);
  const teacherRoute = location.pathname.match(/^\/quizzes\/(\d+)(?:\/exams\/(\d+)(?:\/(projector))?)?$/);
  /** @param {string} code */
  function readCode(code) {
    try { return decodeURIComponent(code); } catch { return code; }
  }

  let copy = $derived(messages[$language]);
  let owner = $state('anonymous');
  let action = $state('');
  let pending = $state(true);
  let error = $state('');
  let email = $state('');
  let password = $state('');
  let saveCurrentWork = $state(false);
  /** @type {HTMLInputElement | undefined} */
  let emailInput = $state();

  /** @param {string} path @param {string} method @param {{email: string, password: string, save_current_work?: boolean}} [data] */
  async function request(path, method, data) {
    const result = await api(path, method, data);
    if (result === undefined) return;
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

  onMount(() => { if (homeRoute) void run(() => request('/owner', 'GET')); });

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
      await request('/auth/' + action, 'POST', { email, password, save_current_work: owner === 'instant' && saveCurrentWork });
      action = '';
      password = '';
    });
  }
</script>

<header>
  <a class="brand" href={studentRoute || joinRoute ? '/student' : '/'}>
    <svg width="36" height="36" viewBox="0 0 36 36" aria-hidden="true"><rect width="36" height="36" rx="11" fill="var(--primary)"/><path d="M9 18l6 6 12-13" fill="none" stroke="var(--on-primary)" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round"/><circle cx="27" cy="27" r="4" fill="#44d697"/></svg>
    {copy.brand}
  </a>
  <div class="preferences">
    <SegmentedControl label={copy.language} value={$language} options={[{value:'fa',label:messages.fa.languageName,text:'فا'},{value:'en',label:messages.en.languageName,text:'EN'}]} onchange={language.set}/>
    <SegmentedControl label={copy.theme} value={$effectiveTheme ?? 'light'} options={[{value:'light',label:copy.lightTheme,text:'☀'},{value:'dark',label:copy.darkTheme,text:'☾'}]} onchange={theme.set}/>
  </div>
</header>

<main>
  {#if developerRoute}
    <section class="profile"><Card><p class="eyebrow">{copy.developer}</p><h1>{developer.name[$language]}</h1><p>{developer.about[$language]}</p><p>{copy.contact}: <a href={'mailto:'+developer.email} dir="ltr">{developer.email}</a></p><a href="/">{copy.home}</a></Card></section>
  {:else if joinRoute}
    <Join code={readCode(joinRoute[1])} />
  {:else if studentRoute}
    <StudentAccount />
  {:else if classRoute}
    <ClassAnalytics id={classRoute[1]} />
  {:else if teacherRoute?.[2]}
    {#if teacherRoute[3]}
      <Projector quizId={teacherRoute[1]} examId={teacherRoute[2]} />
    {:else}
      <TeacherExam quizId={teacherRoute[1]} examId={teacherRoute[2]} />
    {/if}
  {:else if teacherRoute}
    <Editor id={teacherRoute[1]} />
  {:else if homeRoute}
  <section class:landing={owner === 'anonymous'} class:owner-panel={owner !== 'anonymous'} aria-label={copy.brand}>
    {#if owner === 'anonymous'}
    <p class="eyebrow">{copy.eyebrow}</p>
    <h1 id="landing-title">{copy.heading}</h1>
    <p class="intro">{copy.intro}</p>
    {/if}

    {#if owner === 'teacher'}
      <p class="success" role="status">{copy.teacherReady}</p>
      <button disabled={pending} onclick={() => run(async () => {
        await request('/auth/logout', 'POST');
        owner = 'anonymous';
        await request('/owner', 'GET');
      })}>{copy.logout}</button>
    {:else}
      {#if owner === 'instant'}
        <p class="success" role="status">{copy.instantReady}</p>
        <div class="notice">
          <p>{copy.keepQuizzes}</p>
          {#if !action}<button class="primary" disabled={pending} onclick={() => { saveCurrentWork = true; openAccount('register'); }}>{copy.saveCurrentWork}</button>{/if}
        </div>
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
          {#if owner === 'instant'}
            <label><input type="checkbox" bind:checked={saveCurrentWork} /> {copy.saveCurrentWork}</label>
          {/if}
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
            <Button variant="primary" loading={pending} onclick={() => run(() => request('/auth/instant', 'POST'))}>{copy.instant}</Button>
          {:else}
            <button disabled={pending} onclick={() => run(async () => {
              if (!confirm(copy.confirmClear)) return;
              await request('/auth/instant/exit', 'POST');
              owner = 'anonymous';
            })}>{copy.exit}</button>
          {/if}
          <Button disabled={pending} onclick={() => { saveCurrentWork = owner === 'instant'; openAccount('login'); }}>{copy.account}</Button>
        </div>
      {/if}
    {/if}
    {#if pending}<Skeleton label={copy.waiting}/>{/if}
    {#if error}<p class="error" role="alert">{Object.hasOwn(copy.errors, error) ? copy.errors[/** @type {keyof typeof copy.errors} */ (error)] : copy.errors.internal_error}</p>{/if}
  </section>
  {#if owner !== 'anonymous'}
    {#key owner}<Dashboard account={owner === 'teacher'} />{/key}
  {:else if !action}
    <LandingDetails/>
  {/if}
  {:else}
    <section class="profile"><Card><EmptyState title={copy.missingPage}><strong class="not-found">404</strong><p>{copy.missingDescription}</p><a href="/">{copy.home}</a></EmptyState></Card></section>
  {/if}
</main>
{#if homeRoute || developerRoute || (!joinRoute && !studentRoute && !teacherRoute && !classRoute)}
  <footer><span>{copy.brand}</span><a href="/developer">{copy.developer}</a></footer>
{/if}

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
  .brand { display:flex; align-items:center; gap:var(--space-2); color: var(--text); font-weight: 750; text-decoration: none; }
  .preferences, .actions { display: flex; flex-wrap: wrap; align-items: end; gap: var(--space-2); }
  .preferences { flex-wrap:nowrap; }
  main { max-inline-size: 80rem; margin-inline: auto; padding: clamp(1rem, 4vw, 3rem) var(--space-4); }
  .landing {
    max-inline-size: 68rem;
    margin-inline: auto;
    padding: clamp(1.25rem, 5vw, 4rem);
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    background: var(--accent-gradient);
    box-shadow: var(--shadow);
  }
  .owner-panel { margin-block-end: var(--space-4); }
  h1 { margin-block: var(--space-3); font-size: var(--font-hero); line-height: 1.2; }
  .profile { max-inline-size: 42rem; margin-inline:auto; }
  .not-found { font-size:var(--font-hero); color:var(--primary); }
  footer { max-inline-size:68rem; margin-inline:auto; padding:var(--space-4); border-block-start:1px solid var(--border); display:flex; justify-content:space-between; color:var(--muted); font-size:var(--font-sm); }
  @media(max-width:420px) { header { padding:var(--space-2); gap:var(--space-1); flex-wrap:nowrap; } .brand {font-size:var(--font-sm); gap:var(--space-1);} .brand svg {width:28px;height:28px;} .preferences {gap:var(--space-1);} }
  .eyebrow { color: var(--primary); font-size: .875rem; font-weight: 750; margin: 0; }
  .intro { color: var(--muted); margin-block: 0 var(--space-5); }
  label, form { display: grid; gap: var(--space-1); }
  form { gap: var(--space-3); }
  .hint { color: var(--muted); margin-block: var(--space-1); font-size: .875rem; }
  .success, .error { padding: var(--space-2) var(--space-3); border-radius: var(--radius); }
  .success { color: var(--success); background: var(--success-soft); }
  .error { color: var(--error); background: var(--error-soft); }
</style>
