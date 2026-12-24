import unittest,threading,tempfile,os,json,subprocess
from pathlib import Path
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import renderlink as link
import render

class Integration(unittest.TestCase):
    def test_export(self):
        original=Path.cwd()
        prev=link.BASE
        template=Path(__file__).resolve().with_name('Wan-Starter.json')
        with tempfile.TemporaryDirectory() as d:
            video=Path(d)/'source.mp4'
            subprocess.run(['ffmpeg','-loglevel','error','-f','lavfi','-i','color=navy:s=288x512:d=1','-an',str(video)],check=True)
            posts=[]
            queue=[]
            class PC(BaseHTTPRequestHandler):
                def log_message(self,*a):pass
                def send(self,b):
                    if not isinstance(b,bytes):b=json.dumps(b).encode()
                    self.send_response(200);self.send_header('Content-Length',str(len(b)));self.end_headers();self.wfile.write(b)
                def do_GET(self):
                    if self.path.startswith('/view?'):return self.send(video.read_bytes())
                    self.send({'/_renderlink/identity':{'bridge':'RenderLink 2'},'/system_stats':{'devices':[{'name':'cuda:0','vram_free':6*2**30}]},'/queue':{'queue_running':queue,'queue_pending':[]},'/history/token':{'token':{'outputs':{'11':{'images':[{'filename':'x.mp4','type':'output'}]}}}}}[self.path])
                def do_POST(self):
                    posts.append(json.loads(self.rfile.read(int(self.headers['Content-Length']))))
                    self.send({'prompt_id':'token'})
            with ThreadingHTTPServer(('127.0.0.1',0),PC) as server:
                threading.Thread(target=server.serve_forever,daemon=True).start()
                try:
                    link.BASE='http://127.0.0.1:'+str(server.server_port)
                    job=dict(engine='Auto',workflow=str(template),prompt='Rain\nSun',seed=42,seconds=1,draft=True,shape='Portrait')
                    self.assertEqual(link.route(dict(job,minimum=7)),'Mac')
                    queue.append(1);self.assertEqual(link.route(job),'Mac');queue.clear()
                    self.assertEqual(link.route(dict(job,image='ref')),'Mac')
                    render.render(job,d)
                    self.assertEqual(len(posts),2)
                    self.assertEqual(posts[1]['prompt']['4']['inputs']['text'],'Sun')
                    self.assertEqual(posts[1]['prompt']['8']['inputs']['seed'],43)
                    self.assertEqual(posts[0]['prompt']['6']['inputs']['length'],17)
                    self.assertTrue(Path('Cover.jpg').exists())
                    duration=subprocess.check_output(['ffprobe','-v','error','-show_entries','format=duration','-of','csv=p=0','Final.mp4'])
                    self.assertAlmostEqual(float(duration),2,delta=.15)
                finally:
                    link.BASE=prev;os.chdir(original);server.shutdown()
if __name__=='__main__':unittest.main()
