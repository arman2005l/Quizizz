<script>
  import {language} from '../../preferences.js';
  /** @type {{remaining:number,total:number,label:string}} */
  let {remaining,total,label}=$props();
  let formatter=$derived(new Intl.NumberFormat($language==='fa'?'fa-IR-u-nu-arabext':'en-u-nu-latn',{minimumIntegerDigits:2,useGrouping:false}));
  let time=$derived(formatter.format(Math.floor(remaining/60))+':'+formatter.format(remaining%60));
  let fraction=$derived(Math.max(0,Math.min(1,remaining/Math.max(1,total))));
  let tone=$derived(remaining<=60?'error':remaining<=120?'warning':'primary');
</script>
<div class="timer-ring" style:--ring-color={'var(--'+tone+')'} role="timer" aria-label={label+': '+time}>
  <svg viewBox="0 0 100 100" aria-hidden="true">
    <circle class="track" cx="50" cy="50" r="44"/>
    <circle class="arc" cx="50" cy="50" r="44" pathLength="100" stroke-dasharray="100" stroke-dashoffset={100*(1-fraction)}/>
  </svg>
  <strong dir="ltr">{time}</strong>
</div>
<style>
  .timer-ring{position:relative;display:grid;place-items:center;inline-size:100%;aspect-ratio:1;color:var(--ring-color);font-variant-numeric:tabular-nums;container-type:inline-size}
  svg{position:absolute;inset:0;width:100%;height:100%;transform:rotate(-90deg)}
  circle{fill:none;stroke-width:6}
  .track{stroke:var(--surface-muted)}
  .arc{stroke:currentColor;stroke-linecap:round;transition:stroke-dashoffset 1s linear,stroke var(--ease)}
  strong{font-size:clamp(.85rem,23cqi,3rem);line-height:1}
</style>
