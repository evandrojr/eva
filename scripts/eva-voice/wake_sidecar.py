#!/usr/bin/env python3
"""Detecta a palavra de chamada em PCM 16 kHz/s16/mono lido da stdin.

Saida: uma linha JSON por evento. A primeira linha e de prontidao; as
seguintes sao deteccoes. A stdin nunca e gravada em disco.
"""

import os
import sys
import warnings

warnings.filterwarnings("ignore")
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import skstub  # noqa: F401

import argparse
import collections
import json
import os
import sys
import time

import numpy as np
from openwakeword.model import Model

# openWakeWord/onnx imprimem lixo em stderr a cada quadro; o Go o acumularia na memória.
_devnull = os.open(os.environ.get("EVA_WAKE_ERRLOG", os.devnull), os.O_WRONLY | os.O_CREAT | os.O_APPEND)
os.dup2(_devnull, 2)

GATE_RMS = float(os.environ.get("EVA_WAKE_GATE", "0.012"))  # abaixo disso = silêncio
GATE_HOLD = 25  # quadros de 80 ms (2 s) com o modelo ligado após o último som
FRAME_SAMPLES = 1280  # 80 ms a 16 kHz, exigido pelo openWakeWord


WAKE_CONFIG = os.path.expanduser("~/.eva/wake.json")
SPEAKING_FLAG = os.path.expanduser("~/.eva/speaking")
SPOKE_AT = os.path.expanduser("~/.eva/spoke_at")
MUTE_AFTER_SPEECH = 3.0  # s: cobre o áudio atrasado que o EVA ouve ao voltar da fala


def load_words(default_word: str, default_threshold: float) -> dict:
    """Palavras ativas: {nome: (modelo, limiar)}; ~/.eva/wake.json manda."""
    words = {default_word: (default_word, default_threshold)}
    try:
        with open(WAKE_CONFIG, encoding="utf-8") as fh:
            cfg = json.load(fh).get("palavras", {})
    except (OSError, ValueError):
        return words
    selected = {}
    for name, item in cfg.items():
        if not item.get("ativo", True):
            continue
        model = os.path.expanduser(item.get("modelo", name))
        selected[name] = (model, float(item.get("limiar", default_threshold)))
    return selected or words


def speaking_recently() -> bool:
    if os.path.exists(SPEAKING_FLAG):
        return True
    try:
        with open(SPOKE_AT, encoding="utf-8") as fh:
            return time.time() - float(fh.read().strip()) < MUTE_AFTER_SPEECH
    except (OSError, ValueError):
        return False


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--word", default="alexa", help="modelo pre-treinado a usar")
    parser.add_argument("--threshold", type=float, default=0.5, help="limiar de deteccao")
    parser.add_argument("--vad-threshold", type=float, default=0.5, help="filtro Silero VAD")
    parser.add_argument("--noise-suppression", action="store_true", help="redutor Speex")
    parser.add_argument("--cooldown", type=float, default=1.0, help="segundos entre eventos")
    args = parser.parse_args()

    words = load_words(args.word, args.threshold)
    model = Model(
        wakeword_models=[path for path, _ in words.values()],
        vad_threshold=args.vad_threshold,
        enable_speex_noise_suppression=args.noise_suppression,
        inference_framework="onnx",
    )
    available = sorted(model.models.keys())
    # nome devolvido pelo openWakeWord (arquivo sem extensão) -> (nome, limiar)
    by_key = {}
    for name, (path, limit) in words.items():
        key = os.path.splitext(os.path.basename(path))[0]
        match = [k for k in available if k == key or k.startswith(key + "_v")]
        if not match:
            emit({"error": f"modelo {name!r} indisponivel; use um de: {', '.join(available)}"})
            return 2
        by_key[match[0]] = (name, limit)

    emit({"ready": True, "word": ",".join(n for n, _ in by_key.values()), "models": available})

    buffer = bytearray()
    frame_bytes = FRAME_SAMPLES * 2
    next_event = 0.0
    ring = collections.deque(maxlen=12)
    gate_left = 0
    stdin = sys.stdin.buffer

    while True:
        t_top = time.monotonic()
        if len(buffer) < frame_bytes:
            chunk = stdin.read(frame_bytes - len(buffer))
            if not chunk:
                break
            buffer.extend(chunk)
            if len(buffer) < frame_bytes:
                continue

        now_f = time.monotonic()
        frame = np.frombuffer(bytes(buffer[:frame_bytes]), dtype="<i2")
        del buffer[:frame_bytes]
        # Pausa na escuta (EVA transcrevendo/falando): o openWakeWord guarda ~1,5 s
        # de características; sem reset, a chamada antiga dispara de novo ao voltar.
        paused = now_f - t_top > 0.4  # tempo esperando dados, não processando
        if paused:
            model.reset()
            ring.clear()
            gate_left = 0
        # Porta de energia: em silêncio o modelo não roda (poupa a CPU do Celeron).
        # Ao detectar som, alimenta-se o modelo com o último ~1 s guardado.
        rms = float(np.sqrt(np.mean(frame.astype(np.float32) ** 2))) / 32768.0
        ring.append(frame)
        scores = {}
        if rms >= GATE_RMS and gate_left <= 0:
            model.reset()
            for old in list(ring)[:-1]:
                for k, v in model.predict(old).items():
                    scores[k] = max(scores.get(k, 0.0), float(v or 0.0))
        if rms >= GATE_RMS:
            gate_left = GATE_HOLD
        if gate_left <= 0:
            continue
        gate_left -= 1
        for k, v in model.predict(frame).items():
            scores[k] = max(scores.get(k, 0.0), float(v or 0.0))
        now = time.monotonic()
        if now < next_event or speaking_recently():
            continue
        for key, (name, limit) in by_key.items():
            score = float(scores.get(key, 0.0) or 0.0)
            if score >= limit:
                next_event = now + args.cooldown
                emit({"event": "wake", "word": name, "score": round(score, 3)})
                break

    return 0


def emit(payload: dict) -> None:
    sys.stdout.write(json.dumps(payload, ensure_ascii=False) + "\n")
    sys.stdout.flush()


if __name__ == "__main__":
    sys.exit(main())
