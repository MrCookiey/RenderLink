"""Fit a small subpixel network to synthetic edges and stripes. Developer tool."""
import numpy as np
from pathlib import Path
import json

def examples(seed,n):
    rng=np.random.default_rng(seed)
    y,x=np.mgrid[-4.5:5,-4.5:5].astype('f')
    def rand():return rng.random((n,1,1),dtype='f')
    def edge():
        a=rand()*6.283185
        d=x*np.sin(a)+y*np.cos(a)+(rand()-.5)*5
        return np.clip(.5+d/(.08+rand()*2),0,1)
    high=edge()*(1-.6*rand()*edge())
    low=high.reshape(n,5,2,5,2).mean((2,4))
    return low,high[:,4:6,4:6].reshape(n,4)

def train():
    rng=np.random.default_rng(33)
    w=rng.normal(size=(25,64))
    w[:, :25]=np.eye(25)
    w/=np.linalg.norm(w,axis=0)
    w=np.concatenate([w,-w],axis=1)
    a=np.eye(128)*2
    b=np.zeros((128,4))
    for seed in range(24):
        x,y=examples(seed,4096)
        c=x[:,2,2,None]
        h=np.maximum((x.reshape(-1,25)-c)@w,0)
        a+=h.T@h
        b+=h.T@(y-c)
    params=[p.round(7).tolist() for p in [w,np.linalg.solve(a,b)]]
    Path(__file__).with_name('Lite2x.json').write_text(json.dumps(params,separators=(',',':'))+'\n')

if __name__=='__main__':train()
