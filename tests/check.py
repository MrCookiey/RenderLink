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
   client=subprocess.Popen(['./macsim','--desktop'],stdin=subprocess.PIPE,env=dict(os.environ,HOME=str(Path("temp").resolve()),XDG_CONFIG_HOME=str(Path('temp').resolve())),stdout=f)
  for _ in range(150):
   url=Path('mac.url').read_text().strip()
   if url:return 'http://127.0.0.1:18445/#'+url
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
 def desktop(url):
  origin,key=url.split('#')
  assert len(key)==64
  p.unroute(origin)
  p.route(origin,lambda route:route.continue_(headers={**route.request.headers,'X-Control':key}))
  p.goto(origin)
  p.wait_for_selector('html[data-ready=yes]',state='attached',timeout=8000)
 desktop(open('demo.url').read());p.click('[data-page=connect]');p.wait_for_selector('#win');print(p.locator('body').inner_text())
 if p.is_disabled("#export"):p.evaluate("document.querySelector('#ips').add(new Option('192.168.2.25','192.168.2.25'));document.querySelector('#export').disabled=false")
 with p.expect_download() as d:p.click('#export')
 pair=json.load(open(d.value.path()));assert len(pair['Token'])==64
 desktop(initial);p.wait_for_selector('#mac')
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
   desktop(fresh)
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
 subprocess.run(['ffmpeg','-loglevel','error','-i','fixture.mp4','-frames:v','1','fixture.png'],check=True)
 Path('StoryExport').write_text("""#!/bin/sh
set -e
if [ "$1" = scale ]; then
 ffmpeg -loglevel error -i "$2" -vf scale=720:1280 -r 16 "$3"
else
 ffmpeg -loglevel error -i "$3" -i "$4" -filter_complex '[0:v][1:v]concat=n=2:v=1:a=0' "$2"
fi
""")
 Path('StoryExport').chmod(0o700)
 p.select_option('#theme','porcelain')
 p.click('#storyNav')
 p.fill('#idea','White Lexus')
 p.wait_for_function("document.querySelector('#storyMessage').textContent.length>0")
 assert p.input_value('#engine')=='klein'
 p.set_input_files('#reference',['fixture.png']*6)
 p.wait_for_function("document.querySelectorAll('#refGrid canvas').length===6")
 p.locator('#refGrid select').nth(2).select_option('style')
 p.locator('#refGrid select').nth(3).select_option('subtle')
 p.click('#draft')
 p.wait_for_function("document.querySelectorAll('#cards img').length===4",timeout=30000)
 p.wait_for_selector('#pane1')
 p.click('#chapters button:nth-child(1)')
 p.wait_for_selector('#draft:enabled')
 p.locator('#refGrid button').first.click()
 assert p.locator('#refGrid canvas').count()==5
 p.click('#chapters button:nth-child(4)')
 p.select_option('#quality','compact')
 assert '24 fps' in p.inner_text('#qualityHelp')
 p.select_option('#clipLength','5')
 p.select_option('#quality','ultra')
 assert p.input_value('#clipLength')=='2'
 p.select_option('#quality','cinematic')
 p.click('#chapters button:first-child')
 p.select_option('#engine','exact')
 p.set_input_files('#reference','fixture.png')
 p.wait_for_selector('#crop')
 p.once('dialog',lambda d:d.accept())
 p.click('#draft')
 p.wait_for_function("document.querySelectorAll('#cards img').length===1")
 assert p.is_disabled('#animate')
 print('Six references, role selection, video settings and direct photo passed')
 p.click('#chapters button:first-child')
 p.select_option('#engine','realvis')
 p.once('dialog',lambda d:d.accept())
 p.set_input_files('#reference','fixture.png')
 p.wait_for_selector('#crop')
 p.select_option('#aspect','wide')
 assert p.eval_on_selector('#crop','el=>el.width')==1344
 p.select_option('#aspect','tall')
 p.select_option('#angles label:first-child select',label='Wide')
 p.fill('#negative','too much neon')
 p.click('#draft')
 p.wait_for_function("document.querySelectorAll('#cards img').length===4",timeout=20000)
 assert p.is_disabled('#animate')
 with p.expect_download(timeout=30000) as download:
  p.locator('#cards article').first.get_by_text('Save 2× PNG').click()
 import struct
 assert struct.unpack('>II',Path(download.value.path()).read_bytes()[16:24])==(576,1024)
 p.click('#chapters button:first-child')
 p.click('#clearPhoto')
 assert p.is_hidden('#crop')
 print('Reference framing and neural PNG export passed')
 p.click('#chapters button:nth-child(2)')
 images=p.locator('#cards img')
 before=images.evaluate_all('imgs=>imgs.map(i=>i.src)')
 p.locator('#cards article').nth(2).get_by_text('Approve',exact=True).click()
 p.wait_for_selector('#cards .accepted')
 p.locator('#cards article').first.get_by_text('Revise',exact=True).click()
 p.locator('#looks button').last.click()
 assert 'url' in p.eval_on_selector('#after','el=>el.style.filter')
 p.click('#keep')
 p.wait_for_selector('#swap:enabled',timeout=12000)
 assert p.get_attribute('#after','src')!=before[0]
 p.click('#swap')
 p.wait_for_function("url=>document.getElementById('after').src===url",arg=before[0])
 p.fill('#changeText','Make the car blue')
 p.click('#applyEdit')
 p.wait_for_function("url=>document.getElementById('after').src!==url",arg=before[0],timeout=12000)
 p.click('#previousPage')
 after=images.evaluate_all('imgs=>imgs.map(i=>i.src)')
 assert after[0]!=before[0] and after[1:]==before[1:]
 p.locator('#cards article').first.get_by_text('Approve',exact=True).click()
 p.wait_for_function("document.querySelectorAll('#cards .accepted').length===2")
 p.click('#nextPage')
 p.click('#nextPage')
 assert p.locator('#motionStrip img').count()==2
 assert 'Image 3 → Image 1' in p.inner_text('#shotOrder')
 p.fill('#motion','Slow tracking shot')
 p.click('#animate')
 p.wait_for_selector('#videoMeter:visible')
 p.wait_for_function("document.querySelector('#videoMeter').innerText.includes('Shot 1 of 2') && document.querySelector('#videoMeter').innerText.includes('rendering left')", timeout=12000)
 assert 0 < p.eval_on_selector('#videoMeter progress','e=>e.value') < 50
 p.click('#home')
 p.click('#storyNav')
 p.wait_for_function("document.querySelector('#videoMeter').innerText.includes('Shot 2 of 2')",timeout=12000)
 p.wait_for_selector('#reveal',timeout=30000)
 assert p.eval_on_selector('#videoMeter progress','e=>e.value')==100
 assert 'Total time' in p.inner_text('#videoMeter')
 print('Live render step, ETA, navigation and saved MP4 progress passed')
 assert p.locator('#shotLinks a').count()==2 and not errors,errors
 out=next(Path('temp/Movies/RenderLink').glob('Story-*.mp4'))
 assert out.stat().st_size>0
 print('Storyboard approval, revision, shot order and export passed')
 print(p.locator('body').inner_text());p.on('dialog',lambda d:d.accept());p.click('#home');p.click('[data-page=connect]');p.click('#forget');p.wait_for_selector('#change',state='hidden');p.click('#quit')
