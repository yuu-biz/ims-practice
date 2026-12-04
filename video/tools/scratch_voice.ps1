# Reads every line whose clip file is missing, from out/voice.json (written by
# src/export.ts) with a Windows speech voice, into the clip file the
# timeline looks for. The clips are for hearing and measuring the pacing
# only: the licence of the Windows voices for published media has not
# been checked, so a published video needs a voice whose terms allow it.
# Usage: pwsh tools/scratch_voice.ps1 [-List out/voice.json] [-Voice 'Microsoft Haruka Desktop'] [-Rate 1] [-All]
param(
  [string]$List = 'out/voice.json',
  [string]$Voice = 'Microsoft Haruka Desktop',
  [int]$Rate = 1,
  [switch]$All
)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Speech
$synth = New-Object System.Speech.Synthesis.SpeechSynthesizer
$synth.SelectVoice($Voice)
$synth.Rate = $Rate
$format = New-Object System.Speech.AudioFormat.SpeechAudioFormatInfo(48000, [System.Speech.AudioFormat.AudioBitsPerSample]::Sixteen, [System.Speech.AudioFormat.AudioChannel]::Mono)
$lines = Get-Content -Raw -Encoding utf8 $List | ConvertFrom-Json
$made = 0
foreach ($l in $lines) {
  if ((Test-Path $l.file) -and -not $All) { continue }
  New-Item -ItemType Directory -Force (Split-Path $l.file) | Out-Null
  $synth.SetOutputToWaveFile($l.file, $format)
  $synth.Speak($l.speak)
  $made++
}
$synth.SetOutputToNull()
$synth.Dispose()
Write-Output "{""made"": $made, ""voice"": ""$Voice"", ""rate"": $Rate}"
