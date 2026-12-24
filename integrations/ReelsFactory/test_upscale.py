import json,os,subprocess as sp,tempfile,unittest
from pathlib import Path
import numpy as np
from onnx import helper as H, TensorProto as T, save
from upscale import Lite,Onnx,enhance
import render,video_export

def fixture(path,scale=2,dtype=T.FLOAT):
    inp=H.make_tensor_value_info('x',dtype,[1,3,160,160])
    out=H.make_tensor_value_info('y',dtype,[1,3,160*scale,160*scale])
    # A small deterministic ONNX fixture checks the adapter, not image quality.
    op=H.make_node('Resize',['x','','s'],['y'],mode='nearest')
    graph=H.make_graph([op],'resize',[inp],[out],[H.make_tensor('s',T.FLOAT,[4],[1,1,scale,scale])])
    save(H.make_model(graph,ir_version=8,opset_imports=[H.make_opsetid('',13)]),path)

class Video(unittest.TestCase):
    def setUp(self):
        old=Path.cwd()
        temp=tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.addCleanup(os.chdir,old)
        os.chdir(temp.name)

    def test_tiles(self):
        m=Lite()
        a=np.random.default_rng(42).integers(0,256,(131,159,3),dtype=np.uint8)
        expected=np.clip(m.predict(a.astype('f')/255)*255+.5,0,255).astype('uint8')
        np.testing.assert_allclose(enhance(a,m),expected,atol=1)
        with self.assertRaises(ValueError):enhance(np.zeros((2200,2200,3),'B'),m)

    def test_custom(self):
        a=np.full((9,7,3),[30,60,90],dtype=np.uint8)
        for s in (2,4):
            fixture('m.onnx',s)
            np.testing.assert_array_equal(enhance(a,Onnx('m.onnx')),a.repeat(s,0).repeat(s,1))
        fixture('m.onnx',1)
        with self.assertRaises(ValueError):Onnx('m.onnx')
        fixture('m.onnx',2,T.FLOAT16)
        with self.assertRaises(ValueError):Onnx('m.onnx')

    def test_export(self):
        for mode in ['Lite','ONNX','Off']:
            with self.subTest(mode=mode):
                folder=Path.cwd()/mode
                folder.mkdir()
                clip=str(folder/'input.mp4')
                args=['ffmpeg','-loglevel','error','-f','lavfi','-i','testsrc2=size=144x256:rate=15:duration=1']
                if mode!='ONNX':args+=['-f','lavfi','-i','anullsrc=r=48000:cl=stereo:d=1']
                sp.run(args+[clip],check=True)
                fixture(folder/'test.onnx')
                render.render(dict(clips=[clip],shape='Portrait',prompt='',seconds=1,upscale=mode,onnx='test.onnx'),folder)
                streams=json.loads(sp.check_output(['ffprobe','-v','error','-show_streams','-of','json','Final.mp4']))['streams']
                v,a=streams
                self.assertEqual((v['width'],v['height'],v['nb_frames']),(1080,1920,'30'))
                self.assertEqual(a['codec_name'],'aac')
                self.assertLess(abs(float(a['duration'])-1),.06)
                self.assertTrue(Path('Cover.jpg').exists())
                os.chdir(folder.parent)
    def test_bad_input(self):
        with self.assertRaises(RuntimeError):
            video_export.encode_ai('ffmpeg','missing.mp4','out.mp4',Lite(),'null')

    def test_failure_fallback(self):
        self.assertFalse(video_export.silent_export('ffmpeg',['absent.mp4'],'null'))
        sp.run(['ffmpeg','-loglevel','error','-f','lavfi','-i','color=black:size=3000x1600:d=0.04','a.mp4'],check=True)
        class Huge:
            scale=4
        with self.assertRaisesRegex(ValueError,'4.5 megapixels'):
            video_export.encode_ai('ffmpeg','a.mp4','out.mp4',Huge(),'null')
