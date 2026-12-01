<script>
import {chartTooltip} from './tooltip.js';
import ChartData from './ChartData.svelte';
import {language,formatNumber} from '../../preferences.js';
/** @type {{label:string,items:{label:string,value:number|null}[],compact?:boolean}} */
let {label,items,compact=false}=$props();
let width=$derived(compact?120:480);
let height=$derived(compact?44:180);
let points=$derived(items.map((item,index)=>({...item,x:12+($language==='fa'?items.length-1-index:index)*(width-24)/Math.max(1,items.length-1),y:height-12-(item.value??0)/100*(height-24)})));
let path=$derived(points.map((point,index)=>point.value===null?'':((index===0||points[index-1].value===null?'M':'L')+point.x+' '+point.y)).join(' '));
let uid=$props.id();
</script>
<div class="chart-enter" use:chartTooltip role="group" aria-label={label}><svg viewBox={'0 0 '+width+' '+height} role="img" aria-label={label}>
<defs><linearGradient id={uid} x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="var(--primary)" stop-opacity=".23"/><stop offset="100%" stop-color="var(--primary)" stop-opacity="0"/></linearGradient></defs>
{#if !compact}{#each [0,25,50,75,100] as tick}<line x1="12" x2={width-12} y1={height-12-tick/100*(height-24)} y2={height-12-tick/100*(height-24)} stroke="var(--border)"/>{/each}{/if}
{#if points.length&&points.every(point=>point.value!==null)}<path d={path+' L'+points[points.length-1].x+' '+(height-12)+' L'+points[0].x+' '+(height-12)+' Z'} fill={'url(#'+uid+')'}/>{/if}
<path d={path} fill="none" stroke="var(--primary)" stroke-width={compact?2:3} stroke-linecap="round" stroke-linejoin="round"/>
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
{#each points as point}{#if point.value!==null}<circle cx={point.x} cy={point.y} r={compact?2.5:5} fill="var(--primary)" tabindex="0" role="img" data-chart-tip={point.label+': '+formatNumber(Math.round(point.value),$language)+'%'} aria-label={point.label+': '+formatNumber(Math.round(point.value),$language)+'%'}><title>{point.label}: {formatNumber(Math.round(point.value),$language)}%</title></circle>{/if}{/each}
</svg><ChartData {label} {items} suffix="%"/></div>
<style>svg{display:block;width:100%;height:auto}</style>
