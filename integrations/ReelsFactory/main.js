const {app,BrowserWindow,ipcMain,dialog,shell}=require('electron')
const fs=require('fs'), path=require('path'),os=require('os'),{spawn}=require('child_process')
const home=os.homedir(), root=home+'/AI/ReelsFactory/local-v01', bin=root+'/env/bin/', movies=home+'/Movies/Reels Factory'
const {pathToFileURL}=require('url')
const chosenClips=new Set()
let win,child,cancel=false
function stop(){if(child){cancel=true;try{process.kill(-child.pid,'SIGTERM')}catch{}}}
app.on('before-quit',stop)
app.on('window-all-closed',()=>app.quit())
app.whenReady().then(()=>{
 for(const p of [root,movies])fs.mkdirSync(p,{recursive:true})
 win=new BrowserWindow({width:1280,height:890,minWidth:860,minHeight:650,backgroundColor:'#101215',webPreferences:{preload:path.join(__dirname,'preload.js'),sandbox:true}})
 win.webContents.setWindowOpenHandler(()=>({action:'deny'}))
 win.webContents.on('will-navigate',e=>e.preventDefault())
 win.loadFile('index.html')
})
ipcMain.handle('studio',async(e,action,j)=>{
 if(e.sender!==win.webContents)throw Error('Invalid window')
 if(action==='stop')return stop()
 if(action==='status')return {tools:fs.existsSync(bin+'ffmpeg'),ai:fs.existsSync(bin+'mlx_video.ltx_2.generate'),history:fs.readdirSync(movies).filter(n=>/^\d{8}-\d{6}$/.test(n)&&fs.existsSync(movies+'/'+n+'/Final.mp4')).sort().reverse()}
 if(action==='folder')return shell.openPath(movies)
 if(action==='source'){
  if(chosenClips.has(j))return pathToFileURL(j).href
  if(typeof j==='string'&&/^\d{8}-\d{6}$/.test(j))return pathToFileURL(path.join(movies,j,'Final.mp4')).href
  throw Error('Select a clip or a completed export')
 }
 if(action==='preview'&&/^\d{8}-\d{6}$/.test(j))return shell.openPath(movies+'/'+j+'/Final.mp4')
 if(action==='onnx')return (await dialog.showOpenDialog(win,{properties:['openFile'],filters:[{name:'Trusted RGB super-resolution model',extensions:['onnx']}]})).filePaths
 if(action==='workflow')return (await dialog.showOpenDialog(win,{properties:['openFile'],filters:[{name:'Trusted ComfyUI API graph',extensions:['json']}]})).filePaths
 if(['clips','image','music'].includes(action)){const files=(await dialog.showOpenDialog(win,{properties:action==='clips'?['openFile','multiSelections']:['openFile'],filters:[{name:action,extensions:{clips:['mp4','mov','m4v'],image:['png','jpg','jpeg'],music:['wav','mp3','m4a']}[action]}]})).filePaths
 if(action==='clips')for(const file of files)chosenClips.add(file)
 return files}
 if(child)throw Error('A job is running')
 let cmd,args
 if(['tools','ai'].includes(action)){cmd='/bin/bash';args=[path.join(__dirname,'setup.sh'),action]}
 else if(action==='render'){
 if(!j.clips.length&&j.engine!=='Windows'&&!j.offline&&(await dialog.showMessageBox(win,{message:'Allow model downloads for this render? Weights and text encoder may require tens of GB. Review model terms first.',buttons:['Cancel','Allow downloads']})).response!==1)return 'Cancelled'
 cmd=bin+'python';let f=root+'/job-'+Date.now()+'.json';fs.writeFileSync(f,JSON.stringify(j));args=[path.join(__dirname,'render.py'),f]
 }else throw Error('Unknown action')
 cancel=false
 const env={...process.env,PATH:bin+':/Library/Frameworks/Python.framework/Versions/3.12/bin:/opt/homebrew/bin:/usr/local/bin:'+home+'/.local/bin:'+process.env.PATH}
 if(j?.offline)Object.assign(env,{HF_HUB_OFFLINE:'1',TRANSFORMERS_OFFLINE:'1'})
 return new Promise((resolve,reject)=>{
 child=spawn(cmd,args,{cwd:root,env,detached:true})
 for(const stream of [child.stdout,child.stderr])stream.on('data',b=>{if(!win.isDestroyed())win.webContents.send('log',b.toString())})
 child.once('error',reject)
 child.once('close',code=>{child=null;resolve(cancel?'Cancelled':code?'Failed • see log':'Complete')})
 })
})
