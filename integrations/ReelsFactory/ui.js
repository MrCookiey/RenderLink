const $=id=>document.getElementById(id),call=studio.call
let media={clips:[]},importing=false
async function refresh(){
 const s=await call('status')
 $('ready').textContent='FFmpeg '+(s.tools?'✓':'missing')+'   /   MLX '+(s.ai?'✓':'missing')
 $('history').textContent=s.history.length?'':'No exports yet'
 for(const n of s.history.slice(0,6)){const b=document.createElement('button');b.textContent='▶   '+n;b.onclick=()=>play(n,true);$('history').append(b)}
}
$('engine').onchange=()=>{
 $('remote').hidden=$('engine').value==='Mac'
 $('minlabel').hidden=$('engine').value!=='Auto'
}
$('workflow').onclick=async()=>{const p=await call('workflow');if(p.length){media.workflow=p[0];$('chosen').textContent=p[0].split('/').pop()}}
$('upscale').onchange=()=>{
 const mode=$('upscale').value
 $('onnx').hidden=mode!=='ONNX'
 $('aiHint').hidden=mode==='Off'
 if(mode!=='Off')$('quality').selectedIndex=1
 $('quality').disabled=mode!=='Off'
}
$('onnx').onclick=async()=>{const p=await call('onnx');if(p.length){media.onnx=p[0];$('onnx').textContent=p[0].split('/').pop()}}
let ticket=0
function clearPlayer(){
 ++ticket
 const v=$('player');v.pause();v.removeAttribute('src');v.load();v.hidden=true
 $('empty').hidden=false;$('kind').textContent='NO SELECTION';$('caption').textContent='';$('external').hidden=true
}
async function play(key,exported=false){
 clearPlayer()
 const current=ticket
 try{
  const src=await call('source',key)
  if(current!==ticket)return
  const v=$('player')
  $('empty').hidden=true;v.hidden=false
  $('kind').textContent=exported?'EXPORT':'SOURCE'
  $('caption').textContent=key.split('/').pop()
  $('external').hidden=!exported;$('external').onclick=()=>call('preview',key)
  v.onerror=()=>{if(current===ticket)$('caption').textContent='Preview unavailable for this format.'}
  v.src=src
 }catch(e){$('caption').textContent=e.message}
}
function panel(name){
 for(const b of document.querySelectorAll('[data-page]')){
  const on=b.dataset.page===name;b.classList.toggle('active',on);b.setAttribute('aria-pressed',String(on))
  if(on)$('heading').textContent=b.textContent
 }
 $('editor').hidden=name!=='compose';$('settings').hidden=name!=='settings';$('exports').hidden=name!=='exports'
 if(name==='exports')refresh()
}
for(const b of document.querySelectorAll('[data-page]'))b.onclick=()=>panel(b.dataset.page)
panel('compose')
function show(){
 $('clipList').replaceChildren()
 for(const [i,c] of media.clips.entries()){
  const b=document.createElement('button');b.textContent=(i+1)+'　▶　'+c.split('/').pop()
  b.onclick=()=>play(c);$('clipList').append(b)
 }
  $('files').textContent=[...(importing?media.clips:[media.image]),media.music].filter(Boolean).map(f=>f.split('/').pop()).join('  •  ')}
for(const k of ['music','image','clips'])$(k).onclick=async()=>{const p=await call(k);if(p.length)media[k]=k==='clips'?media.clips.concat(p):p[0];if(k==='clips'&&p.length)play(p[0]);show()}
$('reset').onclick=()=>{clearPlayer();media={clips:[]};$('onnx').textContent='Choose ONNX model';$('chosen').textContent='Choose a workflow';show()}
for(const k of ['clipTab','aiTab'])$(k).onclick=()=>{importing=k==='clipTab';$('clipTab').classList.toggle('selected',importing);$('aiTab').classList.toggle('selected',!importing);$('imports').hidden=!importing;$('scenes').hidden=importing;$('go').textContent=importing?'Export reel →':'Generate reel →';show()}
$('folder').onclick=()=>call('folder')
$('stop').onclick=()=>call('stop')
studio.log(s=>{const l=$('log');l.textContent=(l.textContent+s).slice(-5000);l.scrollTop=l.scrollHeight})
for(const k of ['go','tools','ai'])$(k).onclick=async()=>{
 const job={...media,upscale:$('upscale').value,engine:$('engine').value,minimum:$('minimum').value,clips:importing?media.clips:[],draft:!$('quality').selectedIndex}
 for(const id of ['prompt','shape','seconds','seed'])job[id]=$(id).value
 for(const id of ['audio','offline'])job[id]=$(id).checked
 if(k==='go'&&job.upscale==='ONNX'&&!job.onnx)return $('state').textContent='Select a trusted ONNX model'
 if(k==='go'&&!importing&&job.engine!=='Mac'&&!job.workflow)return $('state').textContent='Choose a trusted API workflow first'
 if(k==='go'&&(importing?!job.clips.length:!job.prompt.trim()))return $('state').textContent='Add a scene or clip'
 $('state').textContent=k==='go'?'Rendering…':'Installing…';$('log').textContent=''
 function busy(v){for(const id of ['tools','ai','go'])$(id).disabled=v;$('stop').disabled=!v}
 busy(true)
 try{
  $('state').textContent=await call(k==='go'?'render':k,job)
  if(k==='go'&&$('state').textContent==='Complete'){
   const s=await call('status')
   if(s.history.length)await play(s.history[0],true)
  }
 }
 catch(e){$('state').textContent='Setup required';$('log').textContent=e.message}
 finally{busy(false);refresh()}
}
refresh()
