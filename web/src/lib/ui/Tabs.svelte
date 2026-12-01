<script>
  import SegmentedControl from './SegmentedControl.svelte';
  /** @type {{label:string,value:string,options:{value:string,label:string,text:string}[],onchange:(value:string)=>void}} */
  let props=$props();
</script>
<SegmentedControl {...props}/>
