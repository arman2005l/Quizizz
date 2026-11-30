<script>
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
  let joined = $state(0);
  let now = $state(performance.now());
  let remaining = $derived(Math.max(0, Math.ceil((deadline - now) / 1000)));
  let joinUrl = $derived(exam ? new URL('/j/' + exam.join_code, location.origin).href : '');
  let qrImage = $derived.by(() => {
    if (!joinUrl) return '';
    const qr = qrcode(0, 'M');
    qr.addData(joinUrl);
    qr.make();
    return qr.createDataURL(8, 32);
  });
  let timer = $derived(new Intl.NumberFormat($language === 'fa' ? 'fa-IR-u-nu-arabext' : 'en-u-nu-latn', {
    minimumIntegerDigits: 2, useGrouping: false,
  }));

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
      const participants = await api(path + '/participants');
      joined = participants.count;
    } catch (failure) { error = errorCode(failure); }
    finally { pending = false; }
  }
  async function release() { pending = true; try { await api(path + '/release', 'POST'); await load(false); } catch (failure) { error = errorCode(failure); } finally { pending = false; } }

  onMount(() => {
    void load(false);
    const refresh = setInterval(() => { if (!pending) void load(false); }, 5000);
    const interval = setInterval(() => { now = performance.now(); }, 200);
    return () => { clearInterval(interval); clearInterval(refresh); };
  });
</script>

<a class="back-link" href={'/quizzes/' + quizId}>{copy.backToQuiz}</a>
<ErrorMessage code={error} />
{#if !exam && pending}
  <p role="status">{copy.waiting}</p>
{:else if exam}
  <section class="panel projection">
    <h1 dir="auto">{exam.title}</h1>
    <div class="projection-layout">
      <img src={qrImage} alt={copy.qrAlt} />
      <div class="projector-details">
        <p>{copy.joinCode}</p>
        <strong class="code" dir="ltr">{exam.join_code}</strong>
        <a href={joinUrl} dir="ltr">{joinUrl}</a>
        <p>{remaining ? copy.timeToJoin : copy.entryClosed}</p>
        <strong class="timer" role="timer" dir="ltr">
          {timer.format(Math.floor(remaining / 60))}:{timer.format(remaining % 60)}
        </strong>
        <p>{copy.joined}: {formatNumber(joined, $language)}</p>
        <button disabled={pending} onclick={() => { if (confirm(copy.confirmRelease)) void release(); }}>{copy.releaseResults}</button>
      </div>
    </div>
    {#if remaining}
      <button disabled={pending} onclick={() => { if (confirm(copy.confirmClose)) void load(true); }}>{copy.closeEntry}</button>
    {/if}
  </section>
{/if}

<style>
  .projection { text-align: center; margin-block-start: var(--space-3); }
  h1 { font-size: clamp(2rem, 4vw, 4rem); overflow-wrap: anywhere; margin-block: 0 var(--space-4); }
  .projection-layout { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); align-items: center; gap: var(--space-4); }
  img { display: block; inline-size: min(100%, 36rem); margin-inline: auto; background: white; image-rendering: pixelated; }
  .projector-details { min-inline-size: 0; font-size: clamp(1.2rem, 2.4vw, 2.5rem); }
  .projector-details p { margin-block: var(--space-2); }
  .code, .timer { display: block; line-height: 1.1; font-variant-numeric: tabular-nums; }
  .code { font-size: clamp(2.7rem, 7vw, 7rem); letter-spacing: .045em; }
  .timer { font-size: clamp(2.5rem, 6vw, 5rem); }
  a { overflow-wrap: anywhere; }
  @media (max-width: 46rem) { .projection-layout { grid-template-columns: 1fr; } img { inline-size: min(100%, 21rem); } }
</style>
