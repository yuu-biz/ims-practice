#!/bin/bash
# Builds a video from source: timeline exports, audio, picture, then the
# final mux. Every option after the output file goes to src/export.ts and
# src/render.ts (see src/episode.ts), and two more are read here:
#   --theme paper|night   colour theme of the picture
#   --voice on            mix the recorded lines in (the music ducks under them)
# Examples:
#   tools/build.sh out/registration.mp4
#   tools/build.sh out/clip.mp4 --scenes S09,S10 --pace speakCps=7,pause=0.5 --voice on
# The exports and the soundtrack go to a folder named after the output
# (out/clip.mp4 -> out/clip/), so two builds into one folder do not mix.
# When tools/env.local.sh exists, the picture is drawn under the shared
# resource lock it names (tools/locked.sh); without it, directly.
set -euo pipefail
out=$1; shift
args=("$@")
voice=()
for ((i = 0; i < ${#args[@]}; i += 2)); do
  [ "${args[i]}" = --voice ] && [ "${args[i + 1]:-}" = on ] && voice=(--voice)
done
dir="${out%.mp4}"
mkdir -p "$dir"
node src/export.ts "${args[@]}" --out "$dir"
python -I audio/make_audio.py "$dir/timeline.json" "$dir/audio.wav" "${voice[@]}"
video="${out%.mp4}.video.mp4"
if [ -f tools/env.local.sh ]; then
  source tools/env.local.sh
  bash tools/locked.sh "render-$(basename "$out" .mp4)" 3600 src/render.ts "${args[@]}" --out "$video"
else
  node src/render.ts "${args[@]}" --out "$video"
fi
ffmpeg -v error -y -i "$video" -i "$dir/audio.wav" -map 0:v -map 1:a -c:v copy -c:a aac -b:a 192k -ar 48000 -shortest -movflags +faststart "$out"
rm -f "$video"
ffprobe -v error -show_entries format=duration:stream=codec_name,width,height,r_frame_rate,sample_rate -of compact "$out"
