<script>
import {chartTooltip} from './tooltip.js';
import ChartData from './ChartData.svelte';
import {language,formatNumber} from '../../preferences.js';
/** @type {{value:number,label:string}} */
let {value,label}=$props();
let color=$derived(value>=80?'success':value>=50?'primary':'warning');
let display=$derived(formatNumber(Math.round(value),$language)+'%');
</script>
<div class="chart-ring chart-enter" use:chartTooltip role="group" aria-label={label}>
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<svg viewBox="0 0 100 100" role="img" aria-label={label+': '+display} data-chart-tip={label+': '+display} tabindex="0"><title>{label}: {display}</title><circle cx="50" cy="50" r="43" fill="none" stroke="var(--surface-muted)" stroke-width="10"/><circle cx="50" cy="50" r="43" fill="none" stroke={'var(--'+color+')'} stroke-width="10" stroke-linecap="round" pathLength="100" stroke-dasharray={Math.max(0,Math.min(100,value))+' 100'} transform="rotate(-90 50 50)"/><text x="50" y="55" text-anchor="middle" fill="var(--text)" font-size="19" font-weight="700">{display}</text></svg>
<ChartData {label} items={[{label,value}]} suffix="%"/>
</div>
<style>.chart-ring{inline-size:min(100%,9rem);margin-inline:auto}.chart-ring svg{display:block;width:100%}</style>
