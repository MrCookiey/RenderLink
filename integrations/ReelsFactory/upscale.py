"""Frame-local super-resolution with bounded input tiles and one persistent model."""
import json
from pathlib import Path
import numpy as np

class Lite:
    scale=2
    def __init__(self):
        self.w,self.out=[np.array(p,dtype='f') for p in json.loads(
            Path(__file__).with_name('Lite2x.json').read_text())]

    def predict(self,x):
        h,w=x.shape[:2]
        # Apply a shared 5x5 nonlinear subpixel filter independently to R,G,B.
        a=np.pad(x,((2,2),(2,2),(0,0)),mode='edge')
        patches=np.lib.stride_tricks.sliding_window_view(a,(5,5),axis=(0,1))
        c=x.reshape(-1,1)
        z=(patches.reshape(-1,25)-c)@self.w
        np.maximum(z,0,out=z)
        y=c+z@self.out
        return y.reshape(h,w,3,2,2).transpose(0,3,1,4,2).reshape(h*2,w*2,3)

class Onnx:
    def __init__(self,path):
        import onnxruntime as ort
        self.session=ort.InferenceSession(str(path),providers=['CPUExecutionProvider'])
        inputs=self.session.get_inputs()
        if len(inputs)!=1 or inputs[0].type!='tensor(float)' or len(inputs[0].shape)!=4:
            raise ValueError('Select a single-input float32 NCHW RGB model.')
        self.key=inputs[0].name
        self.scale=self.predict(np.zeros((160,160,3),dtype='f')).shape[0]//160

    def predict(self,x):
        y=self.session.run(None,{self.key:x.transpose(2,0,1)[None]})[0]
        if y.shape not in [(1,3,320,320),(1,3,640,640)] or not np.isfinite(y).all():
            raise ValueError('Expected a finite 2x or 4x RGB output for 160x160 input.')
        return y[0].transpose(1,2,0)

def enhance(rgb,model):
    h,w=rgb.shape[:2]
    s=model.scale
    if h*w*s*s>18000000:
        raise ValueError('Upscaled frame exceeds 18 megapixels. Choose a smaller input or model.')
    result=np.empty((h*s,w*s,3),dtype='uint8')
    a=np.pad(rgb,((16,16+(-h)%128),(16,16+(-w)%128),(0,0)),mode='edge')
    for i in range(0,h,128):
        for j in range(0,w,128):
            tile=a[i:i+160,j:j+160].astype('f')/255
            y=model.predict(tile)
            target=result[i*s:(i+128)*s,j*s:(j+128)*s]
            cut=y[16*s:16*s+target.shape[0],16*s:16*s+target.shape[1]]
            target[:]=np.clip(cut*255+.5,0,255)
    return result
