<script>
  import {onMount,tick} from 'svelte';
  import {api,errorCode} from './api.js';
  import {language,messages,formatNumber} from './preferences.js';
  import ErrorMessage from './ErrorMessage.svelte';
  import ResultReview from './ResultReview.svelte';
  import SaveStudentResult from './SaveStudentResult.svelte';
  import Skeleton from './lib/ui/Skeleton.svelte';
  import TimerRing from './lib/ui/TimerRing.svelte';
  import Button from './lib/ui/Button.svelte';
  import Badge from './lib/ui/Badge.svelte';
  let {code}=$props();
  let copy=$derived(messages[$language]);
  let screen=$state('loading'), error=$state(''), exam=$state(), examState=$state(), result=$state();
  let keepResult=$state(false), busy=$state(false), loading=false, validated=$state(false);
  let serverOffset=$state(0), now=$state(Date.now()), first=$state(''), last=$state(''), student=$state('');
  /** @type {{id:number,prompt:string,options:{id:string,text:string}[]}[]} */
  let questions=$state([]);
  /** @type {Record<string,string>} */
  let answers=$state({});
  /** @type {Record<string,string>} */
  let saving=$state({});
  /** @type {Map<number,Promise<void>>} */
  const writes=new Map();
  let index=$state(0), direction=$state(1), highest=$state(0);
  let remaining=$derived(Math.max(0,Math.ceil((Date.parse(examState?.deadline??'')-now-serverOffset)/1000)||0));
  let releaseRemaining=$derived(Math.max(0,Math.ceil((Date.parse(examState?.results_release_time??'')-now-serverOffset)/1000)||0));
  let question=$derived(questions[index]);
  let step=$derived(screen==='form'?0:screen==='rules'?1:screen==='question'||screen==='review'?2:3);
  let steps=$derived([copy.studentDetails,copy.examRules,copy.answerQuestions,copy.results]);
  let storageKey=$derived('quickquiz-answers-'+code);
  let positionKey=$derived(storageKey+'-position');
  /** @type {HTMLHeadingElement|undefined} */
  let questionHeading=$state();
  /** @param {number} value */
  const number=value=>formatNumber(value,$language);
  function restore() {
    try {
      answers=JSON.parse(localStorage.getItem(storageKey)||'{}')||{};
      highest=Math.max(0,Math.min(questions.length-1,Number(localStorage.getItem(positionKey))||0));
    }catch{}
    index=questions.findIndex(item=>!answers[item.id]);
    if(index<0)index=0;
    if(!examState.allow_back)index=Math.max(index,highest);
  }
  async function load(){
    if(loading)return;
    loading=true;
    try{
      examState=await api('/exams/'+encodeURIComponent(code)+'/state');
      serverOffset=Date.parse(examState.server_time)-Date.now();
      now=Date.now();
      if(['submitted','did_not_start'].includes(examState.status)){
        try{result=await api('/exams/'+encodeURIComponent(code)+'/results');screen='result';error=''}
        catch(failure){if(errorCode(failure)==='results_not_ready'){screen='waiting';error=''}else{error=errorCode(failure);screen='error'}}
      }else if(examState.status==='in_progress'){
        const started=await api('/exams/'+encodeURIComponent(code)+'/start','POST');
        questions=started.questions;
        restore();
        screen='question';
      }else{screen='rules';error=''}
    }catch(failure){
      if(errorCode(failure)==='participant_required'){
        try{exam=await api('/join/'+encodeURIComponent(code));screen=exam.joinable?'form':'error';if(!exam.joinable)error=exam.exists?'exam_closed':'not_found'}
        catch(problem){error=errorCode(problem);screen='error'}
      }else if(screen!=='waiting'){error=errorCode(failure);screen='error'}
    }finally{loading=false}
  }
  async function join(){
    validated=true;
    if(!first.trim()||!last.trim()||busy)return;
    error='';busy=true;
    try{await api('/exams/'+encodeURIComponent(code)+'/join','POST',{first_name:first.trim(),last_name:last.trim(),student_id:student.trim()});await load()}
    catch(failure){error=errorCode(failure)}
    finally{busy=false}
  }
  async function start(){
    if(busy)return;
    busy=true;error='';
    try{
      const started=await api('/exams/'+encodeURIComponent(code)+'/start','POST');
      questions=started.questions;serverOffset=Date.parse(started.server_time)-Date.now();
      examState={...examState,deadline:started.deadline,status:'in_progress'};
      now=Date.now();restore();screen='question';
    }catch(failure){error=errorCode(failure)}
    finally{busy=false}
  }
  /** @param {number} target */
  async function go(target){
    if(!examState.allow_back&&target<highest)return;
    direction=target>=index?1:-1;
    index=target;highest=Math.max(highest,index);
    try{localStorage.setItem(positionKey,String(highest))}catch{}
    screen='question';
    await tick();questionHeading?.focus({preventScroll:true});
  }
  /** @param {{id:string}} option */
  function choose(option){
    if(!question||busy||remaining===0)return;
    const id=question.id;
    answers={...answers,[id]:option.id};
    try{localStorage.setItem(storageKey,JSON.stringify(answers))}catch{}
    saving={...saving,[id]:'saving'};
    const previous=writes.get(id)??Promise.resolve();
    const write=previous.then(async()=>{
      try{
        await api('/exams/'+encodeURIComponent(code)+'/answers','POST',{question_id:id,option_id:option.id});
        if(answers[id]===option.id)saving={...saving,[id]:'saved'};
      }catch{if(answers[id]===option.id)saving={...saving,[id]:'failed'}}
    });
    writes.set(id,write);
    void write.then(()=>{if(writes.get(id)===write)writes.delete(id)});
  }
  async function submit(){
    if(busy)return;
    busy=true;error='';
    try{
      await Promise.all(writes.values());
      await api('/exams/'+encodeURIComponent(code)+'/submit','POST');
      screen='waiting';await load();
    }catch(failure){
      error=errorCode(failure);
      if(['already_submitted','time_over'].includes(error)){screen='waiting';await load()}
    }finally{busy=false}
  }
  onMount(()=>{
    void load();
    const clock=setInterval(()=>{
      now=Date.now();
      if((screen==='question'||screen==='review')&&remaining===0&&!busy)void submit();
    },250);
    const poll=setInterval(()=>{if(screen==='waiting'&&!busy)void load()},3500);
    return()=>{clearInterval(clock);clearInterval(poll)};
  });
</script>

<section class="student panel">
  {#if screen!=='loading'&&screen!=='error'}
    <div class="step-indicator" aria-label={steps[step]}>
      {#each steps as label, position}
        <span class:complete={position<=step} aria-current={position===step?'step':undefined} title={label}></span>
      {/each}
    </div>
    <p class="step-label">{steps[step]}</p>
  {/if}
  <ErrorMessage code={error}/>
  {#if screen==='loading'}
    <Skeleton label={copy.waiting}/>
  {:else if screen==='form'}
    <h1>{copy.joinExam}</h1>
    {#if exam?.title}<p class="subtitle" dir="auto">{exam.title}</p>{/if}
    <form novalidate onsubmit={(event)=>{event.preventDefault();void join()}}>
      <label>{copy.firstName}<input bind:value={first} required maxlength="80" autocomplete="given-name" aria-invalid={validated&&!first.trim()} aria-describedby={validated&&!first.trim()?'first-error':undefined} dir="auto"/>
        {#if validated&&!first.trim()}<span class="field-error" id="first-error">{copy.nameRequired}</span>{/if}
      </label>
      <label>{copy.lastName}<input bind:value={last} required maxlength="80" autocomplete="family-name" aria-invalid={validated&&!last.trim()} aria-describedby={validated&&!last.trim()?'last-error':undefined} dir="auto"/>
        {#if validated&&!last.trim()}<span class="field-error" id="last-error">{copy.nameRequired}</span>{/if}
      </label>
      <label>{copy.studentId}<input bind:value={student} aria-invalid={['student_id_required','student_id_taken'].includes(error)} aria-describedby="student-hint" dir="auto"/><small id="student-hint">{copy.studentIdHint}</small></label>
      <label class="optional"><input type="checkbox" bind:checked={keepResult}/>{copy.optionalAccount}</label>
      <Button type="submit" variant="primary" loading={busy}>{copy.join}</Button>
    </form>
    <p class="center"><a href="/student">{copy.myResults}</a></p>
  {:else if screen==='rules'}
    <h1 dir="auto">{examState?.title}</h1>
    <div class="facts"><Badge>▤ {number(examState?.question_count??0)} {copy.questions}</Badge><Badge>◷ {number(Math.ceil((examState?.duration_sec??0)/60))} {copy.minutes}</Badge></div>
    <p>{copy.rulesText}</p>
    {#if !examState.allow_back}<p class="subtitle">{copy.noBackHint}</p>{/if}
    {#if examState?.description}<div class="description-card"><h2>{copy.descriptionLabel}</h2><div dir="auto">{examState.description}</div></div>{/if}
    <Button class="full" variant="primary" loading={busy} onclick={start}>{copy.startExam}</Button>
  {:else if screen==='question'||screen==='review'}
    <div class="question-top">
      <div class="progress">
        <bdi dir="ltr">{number(screen==='review'?questions.length:index+1)} / {number(questions.length)}</bdi>
        <progress aria-label={copy.questions} max={Math.max(1,questions.length)} value={screen==='review'?questions.length:index+1}></progress>
      </div>
      <div class="small-timer"><TimerRing {remaining} total={examState.duration_sec} label={copy.timeRemaining}/></div>
    </div>
    {#if screen==='question'&&question}
      {#key question.id}
        <div class="question-content" style:--slide={($language==='fa'?-1:1)*direction*12+'px'}>
          <h1 bind:this={questionHeading} tabindex="-1" dir="auto">{question.prompt}</h1>
          <div class="options" aria-label={copy.questions}>
            {#each question.options as option, optionIndex (option.id)}
              <button class:selected={answers[question.id]===option.id} aria-pressed={answers[question.id]===option.id} onclick={()=>choose(option)} disabled={busy}>
                <span class="option-index">{number(optionIndex+1)}</span><span dir="auto">{option.text}</span><span class="selection-mark" aria-hidden="true">{answers[question.id]===option.id?'✓':'○'}</span>
              </button>
            {/each}
          </div>
          <div class="save-status" role="status">
            {#if saving[question.id]==='saving'}◷ {copy.saving}
            {:else if saving[question.id]==='saved'}<span class="saved">✓ {copy.answerSaved}</span>
            {:else if saving[question.id]==='failed'}<span class="field-error">! {copy.answerSaveError}</span>
              <Button onclick={()=>choose({id:answers[question.id]})}>{copy.retrySave}</Button>
            {/if}
          </div>
        </div>
      {/key}
      <div class="action-bar">
        {#if examState.allow_back}<Button disabled={index===0||busy} onclick={()=>go(index-1)}>{copy.previous}</Button>{/if}
        {#if index<questions.length-1}<Button variant="primary" disabled={busy} onclick={()=>go(index+1)}>{copy.next}</Button>
        {:else}<Button variant="primary" disabled={busy} onclick={()=>screen='review'}>{copy.reviewAnswers}</Button>{/if}
      </div>
    {:else}
      <h1>{copy.reviewAnswers}</h1><p>{examState.allow_back?copy.reviewHint:copy.reviewLocked}</p>
      <div class="facts"><Badge tone="success">✓ {copy.answered}</Badge><Badge>○ {copy.unanswered}</Badge><Badge tone="error">! {copy.answerSaveError}</Badge></div>
      <div class="review-grid">
        {#each questions as item, position (item.id)}
          <button class:answered={!!answers[item.id]} class:failed={saving[item.id]==='failed'} disabled={busy||(!examState.allow_back&&position<highest)} aria-label={number(position+1)+' — '+(saving[item.id]==='failed'?copy.answerSaveError:answers[item.id]?copy.answered:copy.unanswered)} onclick={()=>go(position)}>{number(position+1)} <span aria-hidden="true">{saving[item.id]==='failed'?'!':answers[item.id]?'✓':'○'}</span></button>
        {/each}
      </div>
      <div class="action-bar"><Button disabled={busy} onclick={()=>go(index)}>{copy.back}</Button><Button loading={busy} variant="primary" onclick={submit}>{copy.submit}</Button></div>
    {/if}
  {:else if screen==='waiting'}
    <div class="waiting">
      <svg width="128" height="112" viewBox="0 0 128 112" fill="none" aria-hidden="true"><circle cx="64" cy="56" r="49" fill="var(--primary-soft)"/><rect x="31" y="18" width="59" height="76" rx="12" fill="var(--surface)" stroke="var(--primary)" stroke-width="3"/><path d="m43 40 6 6 12-13M43 59h32M43 70h23" stroke="var(--primary)" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"/><circle cx="91" cy="81" r="21" fill="var(--success-soft)" stroke="var(--success)" stroke-width="3"/><path d="m81 81 7 7 13-15" stroke="var(--success)" stroke-width="4" stroke-linecap="round" stroke-linejoin="round"/></svg>
      <h1>{copy.submitted}</h1><p>{copy.waitingReassurance}</p><p class="subtitle">{copy.waitingResults}</p>
      {#if releaseRemaining>0}<div class="waiting-timer"><TimerRing remaining={releaseRemaining} total={Math.max(releaseRemaining,examState?.duration_sec??0)} label={copy.resultsCountdown}/></div><p>{copy.resultsCountdown}</p>
      {:else}<p role="status">{copy.resultsSoon}</p>{/if}
    </div>
  {:else if screen==='result'}
    <ResultReview {result}/>
  {:else}
    <h1>{copy.joinExam}</h1><Button onclick={()=>load()}>{copy.refresh}</Button>
  {/if}
  {#if (screen==='rules'&&keepResult)||screen==='waiting'||screen==='result'}<SaveStudentResult {code} expanded={keepResult}/>{/if}
</section>

<style>
  .student{max-inline-size:42rem;margin-inline:auto;padding:clamp(.875rem,3vw,2rem);overflow-wrap:anywhere}
  h1{margin-block:var(--space-2) var(--space-3);font-size:clamp(1.35rem,4vw,2rem)}
  .student form{display:grid;gap:var(--space-3)}
  form input:not([type=checkbox]){min-block-size:3.25rem;inline-size:100%}
  .student :global(button){min-block-size:3rem}
  .step-indicator{display:flex;gap:var(--space-1)}
  .step-indicator span{flex:1;block-size:4px;background:var(--surface-muted);border-radius:var(--radius-pill)}
  .step-indicator .complete{background:var(--primary)}
  .step-label{color:var(--muted);font-size:var(--font-sm);margin-block:var(--space-2)}
  .subtitle,small{color:var(--muted)}
  .field-error{color:var(--error);font-size:var(--font-sm)}
  .center{text-align:center}
  .facts{display:flex;flex-wrap:wrap;gap:var(--space-2)}
  .description-card{padding:var(--space-3);margin-block:var(--space-3);border:1px solid var(--border);border-radius:var(--radius);background:var(--surface-muted)}
  .description-card div{white-space:pre-wrap;max-block-size:18rem;overflow:auto}
  .description-card h2{font-size:var(--font-base)}
  .optional{display:flex;align-items:center;gap:var(--space-2)}
  .optional input{min-inline-size:1.25rem}
  .student :global(.full){inline-size:100%}
  .question-top{display:flex;align-items:center;gap:var(--space-3)}
  .progress{flex:1;min-inline-size:0;color:var(--muted);font-weight:700;display:grid;gap:var(--space-2)}
  progress{appearance:none;border:0;inline-size:100%;block-size:.375rem;border-radius:var(--radius-pill);background:var(--surface-muted);overflow:hidden}
  progress::-webkit-progress-bar{background:var(--surface-muted)}
  progress::-webkit-progress-value{background:var(--primary);border-radius:var(--radius-pill)}
  progress::-moz-progress-bar{background:var(--primary);border-radius:var(--radius-pill)}
  .small-timer{inline-size:clamp(4.5rem,20vw,6.5rem);flex:none}
  .question-content{animation:question-in var(--duration-normal) var(--easing)}
  @keyframes question-in{from{opacity:0;transform:translateX(var(--slide))}to{opacity:1;transform:translateX(0)}}
  .options{display:grid;gap:var(--space-2)}
  .options button{display:grid;grid-template-columns:2rem minmax(0,1fr) 1.25rem;align-items:center;gap:var(--space-2);text-align:start;min-block-size:4rem;padding:var(--space-2);transition:transform var(--ease),background var(--ease),border-color var(--ease)}
  .options button:active{transform:scale(.98)}
  .option-index{display:grid;place-items:center;border-radius:var(--radius-sm);background:var(--surface-muted);color:var(--muted);block-size:2rem}
  .selected{border:2px solid var(--primary);background:var(--primary-soft);color:var(--primary)}
  .selection-mark{text-align:center;font-size:1.25rem}
  .save-status{min-block-size:2.75rem;display:flex;align-items:center;flex-wrap:wrap;gap:var(--space-2);font-size:var(--font-sm);color:var(--muted)}
  .saved{color:var(--success)}
  .action-bar{position:sticky;bottom:0;z-index:2;display:flex;gap:var(--space-2);padding-block:var(--space-2) max(var(--space-2),env(safe-area-inset-bottom));background:var(--surface);border-block-start:1px solid var(--border)}
  .action-bar :global(button){flex:1;min-inline-size:0;min-block-size:3.25rem}
  .review-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(3.25rem,1fr));gap:var(--space-2);margin-block:var(--space-4)}
  .review-grid .answered{background:var(--success-soft);color:var(--success);border-color:var(--success)}
  .review-grid .failed{background:var(--error-soft);color:var(--error);border-color:var(--error)}
  .waiting{text-align:center}
  .waiting-timer{inline-size:9rem;margin-inline:auto}
</style>
