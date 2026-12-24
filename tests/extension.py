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
 p=b.new_page()
 p.on('dialog' ,lambda d:(print(d.message),d.dismiss()))
 p.on('pageerror',lambda e:print(e))
 html="""<div data-testid="template-workflow-detail"><h2>Wan 2.1 Text to Video</h2><div><span title="wan_2.1_vae.safetensors">VAE</span><button aria-label="Download" id=one></button></div><div><span title="wan2.1_t2v_1.3B_fp16.safetensors">Wan</span></div><div><span title="umt5_xxl_fp8_e4m3fn_scaled.safetensors">Encoder</span></div><button id=all>Download assets &amp; open (9.15 GB)</button><button onclick="document.title='opened'">Just open</button></div>"""
 p.route('**/*',lambda r:r.fulfill(content_type='text/html',body=html))
 p.goto('http://127.0.0.1:8188/')
 check(p,'#one',1,'/vae/')
 check(p,'#all',3,'/vae/')
 p.wait_for_function("document.title==='opened'",timeout=3000)
 html='<a id=hf href="/org/model/resolve/main/loras/demo.safetensors?download=true">Download</a>'
 p.goto('https://huggingface.co/org/model')
 check(p,'#hf',1,'/loras/demo.safetensors')
 b.close()
