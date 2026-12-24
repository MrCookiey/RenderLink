from playwright.sync_api import sync_playwright
import json,os,subprocess,time
from pathlib import Path
from contextlib import contextmanager

@contextmanager
def simulator():
 client=None
 def launch():
  nonlocal client
  with open('mac.url','w') as f:
   client=subprocess.Popen(['./macsim'],env=dict(os.environ,XDG_CONFIG_HOME=str(Path('temp').resolve())),stdout=f)
  for _ in range(150):
   url=Path('mac.url').read_text().strip()
   if url:return url
   time.sleep(.02)
  raise RuntimeError('Client failed to launch')
 def restart():
  client.terminate()
  client.wait(timeout=5)
  return launch()
 try:
  yield launch(),restart
 finally:
  if client is not None:
   client.terminate()
   client.wait(timeout=5)
with simulator() as (initial,restart), sync_playwright() as sp:
 b=sp.chromium.launch(executable_path=__import__('os').getenv('CHROMIUM'),args=['--no-sandbox'])
 p=b.new_page();errors=[];p.on('pageerror',lambda e:errors.append(e));p.set_default_timeout(3500)
 p.goto(open('demo.url').read());p.click('[data-page=connect]');p.wait_for_selector('#win');print(p.locator('body').inner_text())
 if p.is_disabled("#export"):p.evaluate("document.querySelector('#ips').add(new Option('192.168.2.25','192.168.2.25'));document.querySelector('#export').disabled=false")
 with p.expect_download() as d:p.click('#export')
 pair=json.load(open(d.value.path()));assert len(pair['Token'])==64
 p.goto(initial);p.wait_for_selector('#mac')
 p.set_input_files('#file',d.value.path())
 p.wait_for_selector("#open"); assert "cuda:0" in p.inner_text("#device")
 p.wait_for_selector('#metrics strong');assert '4.0 GiB' in p.inner_text('#metrics');assert '1 waiting' in p.inner_text('#counts');p.click('[data-page=models]');p.wait_for_selector('#inventory');assert 'sample.safetensors' in p.inner_text('#inventory');assert not errors,errors
 assert p.request.get("http://127.0.0.1:8189/system_stats").ok
 p.wait_for_selector('#wanDownload:enabled')
 assert 'vae/wan_2.1_vae.safetensors' in p.inner_text('#wanInfo')
 p.click('#wanDownload')
 p.wait_for_function("document.querySelector('#wanDownload').textContent==='Installed'", timeout=12000)
 assert p.is_disabled('#wanDownload')
 print("Paired model download passed")
 p.fill('#modelLinks','https://huggingface.co/example/test/blob/main/loras/test.safetensors?download=true')
 p.click('#reviewLinks')
 assert p.input_value('#routeList select')=='loras'
 p.click('#routeStart')
 p.wait_for_function("document.querySelector('#routeStatus').textContent.startsWith('Complete.')",timeout=15000)
 print("Remote link installation passed")
 # Navigate the same tab to the new session, without a manual refresh.
 for _ in range(3):
  fresh=restart()
  assert initial!=fresh
  stale=p.request.post(fresh.split('#')[0]+'state',headers={'X-Control':initial.split('#')[1]},data={})
  assert stale.status==403
  with p.expect_response(lambda r:r.url.endswith('/state') and r.status==200,timeout=8000):
   p.goto(fresh)
  p.wait_for_selector('#metrics strong')
  p.click('[data-page=models]')
  p.wait_for_selector('#inventory')
  assert 'sample.safetensors' in p.inner_text('#inventory')
  assert 'OFFLINE' not in p.inner_text('#badge') and not errors
  initial=fresh
 print("Same-tab restart passed")
 import render,renderlink
 renderlink.BASE="http://127.0.0.1:8189"
 subprocess.run(["ffmpeg","-loglevel","error","-f","lavfi","-i","color=teal:s=288x512:d=1","-an","fixture.mp4"],check=True)
 render.render(dict(engine="Windows",workflow="Wan-Starter.json",shape="Portrait",prompt="fixture scene",draft=True,seconds=1,seed=42),".")
 assert Path("Final.mp4").stat().st_size>0 and Path("Cover.jpg").exists()
 assert Path("generated0.mp4").read_bytes()==Path("fixture.mp4").read_bytes()
 print("Bridge-to-export passed")
 print(p.locator('body').inner_text());p.on('dialog',lambda d:d.accept());p.click('[data-page=connect]');p.click('#forget');p.wait_for_selector('#change',state='hidden');p.click('#quit')
