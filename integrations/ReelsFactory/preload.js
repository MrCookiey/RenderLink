const {contextBridge,ipcRenderer}=require('electron');contextBridge.exposeInMainWorld('studio',{call:(a,j)=>ipcRenderer.invoke('studio',a,j),log:f=>ipcRenderer.on('log',(_,s)=>f(s))})
