#!/bin/bash
# Mechanical checks of a finished video. Writes everything under
# out/qa/<name>/ so the results of one file stay together.
# Usage: tools/qa.sh out/ims-registration-v1.mp4
set -euo pipefail
f=$1
name=$(basename "$f" .mp4)
dir=out/qa/$name
mkdir -p "$dir"
ffprobe -v error -show_entries format=duration,bit_rate,size:stream=index,codec_name,profile,width,height,pix_fmt,r_frame_rate,nb_frames,sample_rate,channels -of json "$f" > "$dir/ffprobe.json"
# full decode: any error stops with a non-zero status
ffmpeg -hide_banner -nostats -v error -xerror -i "$f" -f null - && echo "decode: ok" > "$dir/decode.txt"
ffmpeg -hide_banner -nostats -i "$f" -vf "blackdetect=d=0.5:pix_th=0.10,freezedetect=n=0.001:d=10" \
  -af "silencedetect=n=-50dB:d=3,ebur128=peak=true" -f null - 2> "$dir/filters.log" || true
grep -E "black_|freeze_|silence_" "$dir/filters.log" > "$dir/detect.txt" || true
grep -A14 "Summary:" "$dir/filters.log" > "$dir/loudness.txt" || true
ffmpeg -v error -y -i "$f" -lavfi "showspectrumpic=s=1600x400:legend=1:scale=log" "$dir/spectrum.png"
ffmpeg -v error -y -i "$f" -lavfi "showwavespic=s=1600x240:split_channels=1" "$dir/wave.png"
# one frame every 20 s at 640 and 390 wide, for small-screen reading
ffmpeg -v error -y -i "$f" -vf "fps=1/20,scale=640:-2:flags=area,tile=4x10:padding=4" -frames:v 1 "$dir/small-640.png"
ffmpeg -v error -y -i "$f" -vf "fps=1/20,scale=390:-2:flags=area,tile=4x10:padding=4" -frames:v 1 "$dir/small-390.png"
sha256sum "$f" > "$dir/sha256.txt"
cat "$dir/decode.txt" "$dir/detect.txt" "$dir/loudness.txt" "$dir/sha256.txt"
