// Módulo compartilhado de voz entre o EVA e a Bonequinha (companhia-virtual):
// captura de áudio, VAD, wake word (openWakeWord), STT (voxtype/whisper),
// listener (orquestra wake→VAD→STT) e saída de áudio.
module github.com/evandrojr/vox

go 1.26.2
