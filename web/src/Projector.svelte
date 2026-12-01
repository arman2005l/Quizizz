<script>
  import Skeleton from './lib/ui/Skeleton.svelte';
  import TimerRing from './lib/ui/TimerRing.svelte';
  import Button from './lib/ui/Button.svelte';
  import {onMount} from 'svelte';
  import qrcode from 'qrcode-generator';
  import {api, errorCode} from './api.js';
  import ErrorMessage from './ErrorMessage.svelte';
  import {language, messages, formatNumber} from './preferences.js';
  /** @type {{quizId: string, examId: string}} */
  let {quizId, examId} = $props();
  let copy = $derived(messages[$language]);
  let path = $derived('/quizzes/' + quizId + '/exams/' + examId);
  /** @type {import('./api.js').Exam | undefined} */
  let exam = $state();
  let pending = $state(true);
  let error = $state('');
  let deadline = $state(0);
  /** @type {{id: number, first_name: string, last_name: string}[]} */
  let names = $state([]);
  let joined = $derived(names.length);
  let connected = $state(false);
  let snapshotVersion = 0;
  let now = $state(performance.now());
  let remaining = $derived(Math.max(0, Math.ceil((deadline - now) / 1000)));
  let publicURL=$state(location.origin);
  let joinUrl = $derived(exam ? new URL('/j/' + exam.join_code, publicURL).href : '');
  let qrImage = $derived.by(() => {
    if (!joinUrl) return '';
    const qr = qrcode(0, 'M');
    qr.addData(joinUrl);
    qr.make();
    return qr.createDataURL(8, 32);
  });
  /** @type {HTMLElement|undefined} */
  let projection=$state();
  let fullscreen=$state(false), fullscreenError=$state(false);
  async function toggleFullscreen(){
    try{
      if(document.fullscreenElement)await document.exitFullscreen();
      else if(projection?.requestFullscreen)await projection.requestFullscreen();
      else fullscreenError=true;
    }catch{fullscreenError=true}
  }

  /** @param {boolean} close */
  async function load(close) {
    pending = true;
    error = '';
    try {
      const started = performance.now();
      /** @type {import('./api.js').Exam} */
      const row = await api(path + (close ? '/close' : ''), close ? 'POST' : 'GET');
      now = performance.now();
      deadline = (started + now) / 2 + Date.parse(row.entry_ends_at) - Date.parse(row.server_time);
      exam = row;
      const version = snapshotVersion;
      if (!connected) {
        const snapshot = await api('/teacher/exams/' + examId + '/snapshot');
        if (!connected && version === snapshotVersion) names = snapshot.participants;
      }
    } catch (failure) { error = errorCode(failure); }
    finally { pending = false; }
  }
  async function release() { pending = true; try { await api(path + '/release', 'POST'); await load(false); } catch (failure) { error = errorCode(failure); } finally { pending = false; } }

  onMount(() => {
    void api('/config').then(data=>{if(data.public_url)publicURL=data.public_url}).catch(()=>{});
    void load(false);
    const source = typeof EventSource === 'undefined' ? null : new EventSource('/api/teacher/exams/' + examId + '/events');
    if (source) {
      source.onerror = () => { connected = false; };
      source.addEventListener('snapshot', event => {
        const snapshot = JSON.parse(event.data);
        snapshotVersion++;
        connected = true;
        names = snapshot.participants;
        exam = snapshot.exam;
        now = performance.now();
        deadline = now + Date.parse(snapshot.exam.entry_ends_at) - Date.parse(snapshot.exam.server_time);
      });
      source.addEventListener('participant_joined', event => {
        const participant = JSON.parse(event.data);
        if (!names.some(name => name.id === participant.id)) names = [...names, participant];
      });
      source.addEventListener('participant_removed', event => {
        const {id} = JSON.parse(event.data);
        names = names.filter(name => name.id !== id);
      });
      source.addEventListener('phase_changed', event => {
        const row = JSON.parse(event.data);
        exam = row;
        now = performance.now();
        deadline = now + Date.parse(row.entry_ends_at) - Date.parse(row.server_time);
      });
    }
    const refresh = setInterval(() => { if (!pending && !connected) void load(false); }, 5000);
    const interval = setInterval(() => { now = performance.now(); }, 200);
    const syncFullscreen=()=>{fullscreen=document.fullscreenElement===projection;fullscreenError=false};
    document.addEventListener('fullscreenchange',syncFullscreen);
    return () => { source?.close(); clearInterval(interval); clearInterval(refresh); document.removeEventListener('fullscreenchange',syncFullscreen); };
  });
</script>

<a class="back-link" href={'/quizzes/' + quizId + '/exams/' + examId}>{copy.backToExam}</a>
<ErrorMessage code={error} />
{#if !exam && pending}
  <Skeleton label={copy.waiting}/>
{:else if exam}
  <section class="panel projection" bind:this={projection}>
    <div class="projection-tools"><Button onclick={toggleFullscreen}>{fullscreen?'↙':'⛶'} {fullscreen?copy.exitFullscreen:copy.fullscreen}</Button></div>
    {#if fullscreenError}<p role="alert">{copy.fullscreenUnavailable}</p>{/if}
    <h1 dir="auto">{exam.title}</h1>
    <div class="projection-layout">
      <div class="qr-card"><img src={qrImage} alt={copy.qrAlt} /></div>
      <div class="projector-details">
        <p>{copy.joinCode}</p>
        <strong class="code" dir="ltr">{exam.join_code}</strong>
        <a href={joinUrl} dir="ltr">{joinUrl}</a>
        <p>{remaining ? copy.timeToJoin : copy.entryClosed}</p>
        <div class="timer"><TimerRing {remaining} total={exam.entry_window_sec} label={copy.timeToJoin}/></div>
        <button disabled={pending} onclick={() => { if (confirm(copy.confirmRelease)) void release(); }}>{copy.releaseResults}</button>
      </div>
    </div>
    <div class="roster" aria-label={copy.joinedNames}>
      <h2>{copy.joinedNames} <span class="live-count" aria-live="polite">{formatNumber(joined,$language)}</span></h2>
      <ul>
        {#each names as participant (participant.id)}
          <li dir="auto">{participant.first_name} {participant.last_name}</li>
        {/each}
      </ul>
    </div>
    {#if remaining}
      <button disabled={pending} onclick={() => { if (confirm(copy.confirmClose)) void load(true); }}>{copy.closeEntry}</button>
    {/if}
  </section>
{/if}

<style>
  .projection { text-align: center; margin-block-start: var(--space-3); }
  .projection:fullscreen{overflow:auto;background:var(--bg);color:var(--text);padding:clamp(1rem,3vw,3rem);border:0;border-radius:0;margin:0}
  .projection-tools{display:flex;justify-content:flex-end;margin-block-end:var(--space-2)}
  h1 { font-size: clamp(2rem, 4vw, 4rem); overflow-wrap: anywhere; margin-block: 0 var(--space-4); }
  .projection-layout { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); align-items: center; gap: var(--space-4); }
  .qr-card{background:#fff;padding:clamp(.5rem,2vw,1.5rem);border-radius:var(--radius-lg);box-shadow:var(--shadow);inline-size:min(100%,36rem);margin-inline:auto}
  img { display: block; inline-size: 100%; margin-inline: auto; background: white; image-rendering: pixelated; }
  .projector-details { min-inline-size: 0; font-size: clamp(1.2rem, 2.4vw, 2.5rem); }
  .projector-details p { margin-block: var(--space-2); }
  .code, .timer { display: block; line-height: 1.1; font-variant-numeric: tabular-nums; }
  .code { font-size: clamp(1.8rem, 6vw, 6rem); letter-spacing: .09em; overflow-wrap:anywhere; }
  .timer { inline-size:clamp(7rem,15vw,13rem);margin-inline:auto; }
  a { overflow-wrap: anywhere; }
  .roster ul { display: flex; flex-wrap: wrap; justify-content: center; gap: var(--space-2); padding: 0; list-style: none; }
  .roster li { font-size: clamp(1.2rem, 2.5vw, 2.75rem); font-weight: 650; padding: var(--space-2) var(--space-4); background: var(--success-soft); color: var(--success); border-radius: var(--radius-pill); overflow-wrap: anywhere; max-inline-size: 100%; animation: appear var(--duration-normal) var(--easing); }
  .roster h2{font-size:clamp(1.5rem,3vw,2.5rem)}
  .live-count{display:inline-block;padding:0 var(--space-2);background:var(--success-soft);color:var(--success);border-radius:var(--radius-pill)}
  @keyframes appear { from { opacity: 0; transform: scale(.9); } to { opacity: 1; transform: scale(1); } }
  @media (prefers-reduced-motion: reduce) { .roster li { animation: none; } }
  @media (max-width: 46rem) { .projection-layout { grid-template-columns: minmax(0,1fr); } .qr-card { inline-size: min(100%, 21rem); } }
</style>
