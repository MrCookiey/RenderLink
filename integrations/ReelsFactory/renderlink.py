"""Route a scene once. Only read requests are retried after submission."""
import json, os, time, uuid, shutil, urllib.request, urllib.parse, urllib.error
from pathlib import Path

BASE='http://127.0.0.1:8188'
class LocalOnly(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args):
        return None
opener=urllib.request.build_opener(urllib.request.ProxyHandler({}),LocalOnly())
def request(route,data=None,timeout=8):
    body=None if data is None else json.dumps(data).encode()
    req=urllib.request.Request(BASE+route,body,{'Content-Type':'application/json'})
    return opener.open(req,timeout=timeout)
def api(route,data=None):
    with request(route,data) as response:
        return json.load(response)
def route(job):
    mode=job.get('engine','Mac')
    if mode=='Mac':return 'Mac'
    if job.get('image') or job.get('audio'):
        if mode=='Auto':return 'Mac'
        raise ValueError('Reference images and generated audio require Mac mode.')
    try:
        if api('/_renderlink/identity').get('bridge')!='RenderLink 2':
            raise ValueError('Start the RenderLink 2 Mac app')
        devices=api('/system_stats')['devices']
        gpu=next((d for d in devices if 'cuda' in d['name'].lower()),None)
        if not gpu:raise ValueError('No CUDA device')
        if mode=='Windows':return 'Windows'
        q=api('/queue')
        if not q['queue_running'] and not q['queue_pending'] and gpu.get('vram_free',0)>=float(job.get('minimum',4))*2**30:
            return 'Windows'
        print('PC busy or below free VRAM threshold.',flush=True)
    except (OSError,ValueError,KeyError,TypeError) as err:
        if mode!='Auto':raise
        print('PC unavailable:',err,flush=True)
    return 'Mac'
def workflow(job,prompt,seed,w,h,sec):
    graph=json.loads(Path(job['workflow']).read_text())
    if not isinstance(graph,dict) or not graph or not all(isinstance(n,dict) and 'class_type' in n for n in graph.values()):
        raise ValueError('Use ComfyUI API format, not the editor workflow.')
    if '{{prompt}}' not in json.dumps(graph):raise ValueError('Add {{prompt}} to your positive prompt input.')
    numbers={'{{seed}}':seed,'{{width}}':w,'{{height}}':h,'{{seconds}}':sec,'{{frames}}':24*sec+1,'{{frames16}}':16*sec+1}
    def fill(x):
        if isinstance(x,list):return [fill(i) for i in x]
        if isinstance(x,dict):return {k:fill(v) for k,v in x.items()}
        if isinstance(x,str):return numbers.get(x,x.replace('{{prompt}}',prompt))
        return x
    return fill(graph)
def render_scene(job,prompt,i,w,h,sec):
    graph=workflow(job,prompt,int(job['seed'])+i,w,h,sec)
    try:pid=api('/prompt',{'prompt':graph,'client_id':str(uuid.uuid4())})['prompt_id']
    except urllib.error.HTTPError as e:
        raise RuntimeError('ComfyUI rejected the workflow: '+e.read(900).decode(errors='replace')) from e
    except Exception as e:
        raise RuntimeError('Submission unconfirmed. Check the PC queue before retrying.') from e
    print('Windows job',pid,flush=True)
    Path(f'job{i}.txt').write_text(pid)
    deadline=time.monotonic()+7200
    while time.monotonic()<deadline:
        try:entry=api('/history/'+urllib.parse.quote(pid,safe='')).get(pid)
        except (OSError,ValueError):
            time.sleep(4);continue
        if entry:break
        time.sleep(2)
    else:raise TimeoutError('Check Windows history for '+pid)
    if entry.get('status',{}).get('status_str')=='error':raise RuntimeError('ComfyUI failed: '+pid)
    for node in entry.get('outputs',{}).values():
        for key in ('videos','gifs','images'):
            for f in node.get(key,[]):
                ext=Path(f.get('filename','')).suffix.lower()
                if f.get('type')!='output' or ext not in ('.mp4','.webm','.mov','.mkv'):continue
                dest=Path(f'generated{i}'+ext).resolve()
                tmp=dest.with_suffix('.partial')
                query=urllib.parse.urlencode({k:f.get(k,'') for k in ('filename','type','subfolder')})
                with request('/view?'+query,timeout=120) as response,tmp.open('wb') as output:
                    shutil.copyfileobj(response,output)
                    output.flush()
                    if tmp.stat().st_size==0 or int(response.headers.get('Content-Length',tmp.stat().st_size))!=tmp.stat().st_size:
                        raise IOError('Incomplete clip. Retrieve from Windows history.')
                os.replace(tmp,dest)
                return str(dest)
    raise ValueError('Workflow must save a video to the ComfyUI output folder.')
