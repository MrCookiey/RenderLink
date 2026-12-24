if(location.origin==='http://127.0.0.1:18444'){
  chrome.runtime.onMessage.addListener((msg,sender,reply)=>{
    if(!document.getElementById('routeList')||!Array.isArray(msg?.links))return
    const badge=document.getElementById('badge')
    if(badge&&!badge.textContent.includes('CUDA ONLINE')){reply('offline');return}
    window.dispatchEvent(new CustomEvent('renderlink-review',{detail:JSON.stringify(msg.links)}))
    reply(true)
  })
}else if(['https://huggingface.co','http://127.0.0.1:8188'].includes(location.origin)){
  const wan={
    'wan2.1_t2v_1.3B_fp16.safetensors':'diffusion_models',
    'umt5_xxl_fp8_e4m3fn_scaled.safetensors':'text_encoders',
    'wan_2.1_vae.safetensors':'vae'
  }
  const wan22=[
    "https://huggingface.co/Comfy-Org/Wan_2.2_ComfyUI_Repackaged/resolve/main/split_files/diffusion_models/wan2.2_i2v_high_noise_14B_fp8_scaled.safetensors",
    "https://huggingface.co/Comfy-Org/Wan_2.2_ComfyUI_Repackaged/resolve/main/split_files/diffusion_models/wan2.2_i2v_low_noise_14B_fp8_scaled.safetensors",
    "https://huggingface.co/Comfy-Org/Wan_2.2_ComfyUI_Repackaged/resolve/main/split_files/loras/wan2.2_i2v_lightx2v_4steps_lora_v1_low_noise.safetensors",
    "https://huggingface.co/Comfy-Org/Wan_2.2_ComfyUI_Repackaged/resolve/main/split_files/loras/wan2.2_i2v_lightx2v_4steps_lora_v1_high_noise.safetensors"
]
  function direct(value){
    try{
      const u=new URL(value,location.href)
      if(u.origin!=='https://huggingface.co'||u.username||u.password||!/^\/[^/]+\/[^/]+\/(resolve|blob)\/[^/]+\/.+\.safetensors$/i.test(u.pathname))return
      return u.origin+u.pathname.replace('/blob/','/resolve/')
    }catch{}
  }
  async function templateLinks(root,names){
    const links=new Map()
    function add(value){
      const link=direct(value)
      if(link)links.set(link.split('/').pop(),link)
    }
    for(const link of wan22)add(link)
    for(const a of root.querySelectorAll('a[href]'))add(a.href)
    for(const name of names)if(Object.hasOwn(wan,name)&&!links.has(name))add('https://huggingface.co/Comfy-Org/Wan-2.1/resolve/main/split_files/'+wan[name]+'/'+name)
    if(names.some(n=>!links.has(n))){
      const title=root.querySelector('h2')?.textContent.trim()
      const json=async path=>(await fetch(path,{signal:AbortSignal.timeout(6000)})).json()
      const index=await json('/templates/index.json')
      const entry=index.flatMap(g=>g.templates||[]).find(t=>t.title===title)
      if(entry&&/^[\w.-]+$/.test(entry.name)){
        const graph=await json('/templates/'+entry.name+'.json')
        function collect(g){
          for(const node of g.nodes||[])for(const model of node.properties?.models||[])add(model.url)
          for(const nested of g.definitions?.subgraphs||[])collect(nested)
        }
        collect(graph)
      }
    }
    if(!names.length||names.some(n=>!links.has(n)))throw Error('Missing model link')
    return names.map(n=>links.get(n))
  }
  async function review(links){
    const result=await chrome.runtime.sendMessage({links}).catch(()=>false)
    if(result==='offline')throw Error('offline')
    if(!result)throw Error('dashboard')
  }
  window.addEventListener('click',async event=>{
    if(!event.isTrusted||event.button!==0||event.altKey||event.metaKey||event.ctrlKey||event.shiftKey)return
    const el=event.target.closest?.('a[href],button,[role=button]')
    if(!el)return
    const link=el.href&&/\/resolve\//.test(el.href)&&direct(el.href)
    const root=el.closest('[data-testid="template-workflow-detail"]')
    const label=[el.innerText,el.title,el.getAttribute('aria-label')].join(' ').trim()
    const all=root&&/download assets (?:&|and) open/i.test(label)
    const filePage=location.hostname==='huggingface.co'&&/^download\b/i.test(label)&&direct(location.href)
    let row=el
    if(!link&&!filePage&&!all){
      if(!root||!el.matches('button,[role=button]'))return
      while(row&&row!==root&&!row.querySelector('[title$=".safetensors"]'))row=row.parentElement
      if(!row||row===root||row.querySelectorAll('[title$=".safetensors"]').length!==1)return
      if(label&&!/download/i.test(label))return
    }
    event.preventDefault()
    event.stopImmediatePropagation()
    try{
      let links
      if(link||filePage)links=[link||filePage]
      else{
        const names=[...new Set([...((all?root:row).querySelectorAll('[title$=".safetensors"]'))].map(n=>n.title))]
        links=await templateLinks(root,names)
      }
      await review(links)
      if(all)Array.from(root.querySelectorAll('button')).find(b=>b.innerText.trim()==='Just open')?.click()
    }catch(err){
      if(err.message==='offline')alert('Wait for CUDA ONLINE in RenderLink before trying again.')
      else if(err.message==='dashboard')alert('Refresh the RC6 RenderLink dashboard in this browser, then reload ComfyUI and retry.')
      else alert('Could not find model URLs in this template. Paste public Hugging Face links into RenderLink → Models → Send models to Windows.')
    }
  },true)
}
