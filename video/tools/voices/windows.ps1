# Speaks the lines of a jobs file (see tools/voice.ts) with a Windows
# speech voice. The clips are for hearing and measuring the pacing only:
# whether the Windows voices may be used in a published video has not
# been checked, so a published video needs a voice whose terms allow it.
# Options: voice (default 'Microsoft Haruka Desktop'), rate (-10 to 10, default 1).
param([Parameter(Mandatory)][string]$Jobs)
$ErrorActionPreference = 'Stop'
$j = Get-Content -Raw -Encoding utf8 $Jobs | ConvertFrom-Json
$voice = if ($j.options.voice) { $j.options.voice } else { 'Microsoft Haruka Desktop' }
$rate = if ($j.options.rate) { [int]$j.options.rate } else { 1 }
Add-Type -AssemblyName System.Speech
$synth = New-Object System.Speech.Synthesis.SpeechSynthesizer
$synth.SelectVoice($voice)
$synth.Rate = $rate
$format = New-Object System.Speech.AudioFormat.SpeechAudioFormatInfo(48000, [System.Speech.AudioFormat.AudioBitsPerSample]::Sixteen, [System.Speech.AudioFormat.AudioChannel]::Mono)
foreach ($l in $j.lines) {
  $synth.SetOutputToWaveFile($l.file, $format)
  $synth.Speak($l.text)
}
$synth.SetOutputToNull()
$synth.Dispose()
