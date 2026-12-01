<script>
import LineAreaChart from './LineAreaChart.svelte';
/** @type {{label:string,items:{label:string,value:number|null}[]}} */
let {label,items}=$props();
</script>
<div class="spark"><LineAreaChart {label} {items} compact/></div>
<style>.spark{inline-size:7.5rem}</style>
