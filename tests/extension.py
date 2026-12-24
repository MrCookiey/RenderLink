from pathlib import Path
import tempfile,os
from playwright.sync_api import sync_playwright

ext=str(Path('RenderLink-Bridge').resolve())
with sync_playwright() as sp, tempfile.TemporaryDirectory() as tmp:
 b=sp.chromium.launch(executable_path=os.environ['CHROMIUM'],args=['--no-sandbox']).new_context() if os.getenv('MOCK_BRIDGE') else sp.chromium.launch_persistent_context(tmp,channel='chromium',executable_path=os.getenv('CHROMIUM'),args=['--no-sandbox','--disable-extensions-except='+ext,'--load-extension='+ext])
 if os.getenv('MOCK_BRIDGE'):
  script="""window.chrome=window.chrome||{}; window.chrome.runtime={sendMessage:async msg=>{window.sent=msg;return true},onMessage:{addListener:fn=>window.receive=fn}}"""
  b.add_init_script(script=script+';'+Path(ext+'/bridge.js').read_text())
 dashboard=b.new_page()
 dashboard.route('**/*',lambda r:r.fulfill(content_type='text/html',body="""<div id=routeList></div><script>window.addEventListener('renderlink-review',e=>routeList.innerText=e.detail)</script>"""))
 dashboard.goto('http://127.0.0.1:18444/')
 def check(p,sel,n,expected):
  dashboard.evaluate("routeList.innerText=''")
  p.evaluate("window.sent=null")
  p.click(sel)
  if os.getenv("MOCK_BRIDGE"):
   p.wait_for_function("window.sent!==null",timeout=4000)
   dashboard.evaluate("msg=>receive(msg,{},()=>{})",p.evaluate('window.sent'))
  dashboard.wait_for_function("routeList.innerText.length>0",timeout=5000)
  import json
  links=json.loads(dashboard.inner_text('#routeList'))
  assert len(links)==n and expected in links[0],links
  print(sel,'passed')
  return links
 p=b.new_page()
 p.on('dialog' ,lambda d:(print(d.message),d.dismiss()))
 p.on('pageerror',lambda e:print(e))
 html="""<div data-testid="template-workflow-detail"><h2>Wan 2.1 Text to Video</h2><div><span title="wan_2.1_vae.safetensors">VAE</span><button aria-label="Download" id=one></button></div><div><span title="wan2.1_t2v_1.3B_fp16.safetensors">Wan</span></div><div><span title="umt5_xxl_fp8_e4m3fn_scaled.safetensors">Encoder</span></div><button id=all>Download assets &amp; open (9.15 GB)</button><button onclick="document.title='opened'">Just open</button></div>"""
 p.route('**/*',lambda r:r.fulfill(content_type='text/html',body=html))
 p.goto('http://127.0.0.1:8188/')
 check(p,'#one',1,'/vae/')
 check(p,'#all',3,'/vae/')
 p.wait_for_function("document.title==='opened'",timeout=3000)
 files=["https://huggingface.co/Comfy-Org/Wan_2.2_ComfyUI_Repackaged/resolve/main/split_files/diffusion_models/wan2.2_i2v_high_noise_14B_fp8_scaled.safetensors","https://huggingface.co/Comfy-Org/Wan_2.2_ComfyUI_Repackaged/resolve/main/split_files/diffusion_models/wan2.2_i2v_low_noise_14B_fp8_scaled.safetensors","https://huggingface.co/Comfy-Org/Wan_2.2_ComfyUI_Repackaged/resolve/main/split_files/loras/wan2.2_i2v_lightx2v_4steps_lora_v1_low_noise.safetensors","https://huggingface.co/Comfy-Org/Wan_2.2_ComfyUI_Repackaged/resolve/main/split_files/loras/wan2.2_i2v_lightx2v_4steps_lora_v1_high_noise.safetensors"]
 html=html.replace('Wan 2.1 Text to Video','Wan 2.2 14B Image to Video').replace('wan2.1_t2v_1.3B_fp16.safetensors',files[0].split('/')[-1])
 html=html.replace('<button id=all>', ''.join(f'<div><span title="{url.split("/")[-1]}">model</span><button aria-label="Download" id=m{i}></button></div>' for i,url in enumerate(files[1:]))+'<button id=all>')
 p.reload()
 assert set(files).issubset(check(p,'#all',6,'/vae/'))
 check(p,'#m1',1,'/loras/')
 html=html.replace(files[0].split('/')[-1],'nested.safetensors')
 p.route('**/templates/index.json',lambda r:r.fulfill(json=[{'templates':[{'title':'Wan 2.2 14B Image to Video','name':'nested'}]}]))
 model={'url':'https://huggingface.co/example/test/resolve/main/vae/nested.safetensors'}
 nested={'nodes':[{'properties':{'models':[model]}}]}
 p.route('**/templates/nested.json',lambda r:r.fulfill(json={'nodes':[],'definitions':{'subgraphs':[nested]}}))
 p.reload()
 assert model['url'] in check(p,'#all',6,'/vae/')
 html='<a id=hf href="/org/model/resolve/main/loras/demo.safetensors?download=true">Download</a>'
 p.goto('https://huggingface.co/org/model')
 check(p,'#hf',1,'/loras/demo.safetensors')
 b.close()
