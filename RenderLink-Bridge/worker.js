chrome.runtime.onMessage.addListener((msg,sender,reply)=>{
  if(!['https://huggingface.co','http://127.0.0.1:8188'].includes(sender.origin)||!Array.isArray(msg?.links))return
  ;(async()=>{
    const tabs=await chrome.tabs.query({url:'http://127.0.0.1/*'})
    for(const tab of tabs){
      if(!tab.url?.startsWith('http://127.0.0.1:18444/'))continue
      try{
        const status=await chrome.tabs.sendMessage(tab.id,{links:msg.links})
        if(status){
          await chrome.tabs.update(tab.id,{active:true})
          await chrome.windows.update(tab.windowId,{focused:true})
          return status
        }
      }catch{}
    }
    return false
  })().then(reply,()=>reply(false))
  return true
})
