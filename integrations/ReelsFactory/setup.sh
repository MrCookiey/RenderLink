#!/bin/bash
set -eu
cd "$HOME/AI/ReelsFactory/local-v01"
if [[ "$1" == tools ]]; then
 if [[ ! -x env/bin/python ]]; then
   if command -v uv >/dev/null; then uv venv --seed --python 3.12 env
   else
     for py in python3.12 python3.11 python3.13 python3; do
       if "$py" -c 'import sys,platform;assert sys.version_info>=(3,11) and platform.machine()=="arm64"' 2>/dev/null; then "$py" -m venv env; break; fi
     done
   fi
 fi
 [[ -x env/bin/python ]] || { echo 'Install ARM64 Python 3.12 or uv, then retry.'; exit 1; }
 env/bin/python -m pip install imageio-ffmpeg==0.6.0 numpy onnxruntime
 ln -sf "$(env/bin/python -c 'import imageio_ffmpeg;print(imageio_ffmpeg.get_ffmpeg_exe())')" env/bin/ffmpeg
else
 env/bin/python -m pip install https://github.com/Blaizzy/mlx-video/archive/87db56a51758fefb748a359b90a5283bb8ba4837.zip
 env/bin/mlx_video.ltx_2.generate --help >/dev/null
fi
